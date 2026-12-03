package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/chenyan/wheels/ai"
	"github.com/chenyan/wheels/ai/agents/memory"
	"github.com/goccy/go-yaml"
)

const (
	autoMemoryConversationMaxChars = 24000
	autoMemoryMaxItems             = 3
)

type extractedMemory struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Type        string `json:"type"`
	Content     string `json:"content"`
	Index       string `json:"index"`
}

type extractedMemoryPayload struct {
	Memories []extractedMemory `json:"memories"`
}

func (a *Agent) maybeExtractSessionMemory(ctx context.Context, history *[]ai.ModelMessage) error {
	if !memory.MemoryEnabled() || strings.TrimSpace(a.memoryWorkdir) == "" || history == nil {
		return nil
	}
	msgs := *history
	if len(msgs) == 0 {
		return nil
	}
	a.memoryCursorMu.Lock()
	startIdx := a.lastExtractedMsgCount
	if startIdx > len(msgs) {
		startIdx = 0
	}
	if startIdx >= len(msgs) {
		a.memoryCursorMu.Unlock()
		return nil
	}
	delta := append([]ai.ModelMessage(nil), msgs[startIdx:]...)
	a.memoryCursorMu.Unlock()

	text := strings.TrimSpace(renderHistoryText(delta))
	if text == "" {
		return nil
	}
	text = ai.TruncateTailRunes(text, autoMemoryConversationMaxChars)
	memories, err := a.extractMemoriesFromConversation(ctx, text)
	if err != nil {
		return err
	}
	a.memoryCursorMu.Lock()
	if len(msgs) > a.lastExtractedMsgCount {
		a.lastExtractedMsgCount = len(msgs)
	}
	a.memoryCursorMu.Unlock()
	if len(memories) == 0 {
		return nil
	}
	return persistExtractedMemories(a.memoryWorkdir, memories)
}

func (a *Agent) extractMemoriesFromConversation(ctx context.Context, conversation string) ([]extractedMemory, error) {
	maxTokens := int64(900)
	req := &ai.Gen{
		Model: a.Config.Model,
		System: strings.Join([]string{
			"You extract durable workspace memories from a single completed session.",
			"Only keep facts likely to remain useful across sessions.",
			"Do NOT include ephemeral task state, transient tool output, secrets, or credentials.",
			"Return strict JSON only: {\"memories\":[...]}",
		}, "\n"),
		Messages: []ai.ModelMessage{ai.UserText(strings.Join([]string{
			"Extract up to 3 long-lived memories from this conversation.",
			"Each memory must include: name, description, type, content, index.",
			"type must be one of: user, feedback, project, reference.",
			"description and index should be one line.",
			"If nothing durable exists, return {\"memories\":[]}.",
			"",
			"Conversation:",
			conversation,
		}, "\n"))},
		MaxTokens: &maxTokens,
	}
	out, err := a.provider.Generate(ctx, req)
	if err != nil || out == nil {
		return nil, err
	}
	a.addSideUsage(a.Config.Model, out.Usage)
	payload := strings.TrimSpace(out.Text)
	if payload == "" {
		return nil, nil
	}
	var data extractedMemoryPayload
	if err := json.Unmarshal([]byte(payload), &data); err != nil {
		m := regexp.MustCompile(`\{[\s\S]*\}`).FindString(payload)
		if strings.TrimSpace(m) == "" {
			return nil, nil
		}
		if err := json.Unmarshal([]byte(m), &data); err != nil {
			return nil, nil
		}
	}
	if len(data.Memories) > autoMemoryMaxItems {
		data.Memories = data.Memories[:autoMemoryMaxItems]
	}
	outList := make([]extractedMemory, 0, len(data.Memories))
	for _, m := range data.Memories {
		mt := memory.ParseMemoryType(strings.TrimSpace(m.Type))
		if mt == "" {
			continue
		}
		m.Type = string(mt)
		m.Name = strings.TrimSpace(m.Name)
		m.Description = oneLine(strings.TrimSpace(m.Description))
		m.Content = strings.TrimSpace(m.Content)
		m.Index = oneLine(strings.TrimSpace(m.Index))
		if m.Name == "" || m.Description == "" || m.Content == "" {
			continue
		}
		if m.Index == "" {
			m.Index = m.Description
		}
		outList = append(outList, m)
	}
	return outList, nil
}

func persistExtractedMemories(workdir string, memories []extractedMemory) error {
	if len(memories) == 0 {
		return nil
	}
	root, err := memory.MemRootClean(workdir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	entrypoint, err := memory.MemEntrypoint(workdir)
	if err != nil {
		return err
	}
	indexBody, _ := os.ReadFile(entrypoint)
	index := string(indexBody)
	now := time.Now().UTC().Format("20060102-150405")
	for i, m := range memories {
		base := slugify(m.Name)
		if base == "" {
			base = "session-memory"
		}
		rel := filepath.ToSlash(filepath.Join("auto", fmt.Sprintf("%s-%s-%d.md", now, base, i+1)))
		abs, err := memory.ValidateMemKey(workdir, rel)
		if err != nil {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			continue
		}
		fmBytes, err := yaml.Marshal(memory.MemoryFrontmatter{
			Name:        m.Name,
			Description: m.Description,
			Type:        m.Type,
		})
		if err != nil {
			continue
		}
		body := "---\n" + strings.TrimRight(string(fmBytes), "\n") + "\n---\n\n" + m.Content + "\n"
		if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
			continue
		}
		line := fmt.Sprintf("- [%s](%s) — %s", m.Name, rel, m.Index)
		if !strings.Contains(index, line) {
			if strings.TrimSpace(index) != "" && !strings.HasSuffix(index, "\n") {
				index += "\n"
			}
			index += line + "\n"
		}
	}
	return os.WriteFile(entrypoint, []byte(index), 0o644)
}

func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.Join(strings.Fields(s), " ")
}

var slugNonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = slugNonAlnum.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 48 {
		s = strings.Trim(s[:48], "-")
	}
	return s
}
