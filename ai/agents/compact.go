package agents

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chenyan/wheels/ai"
)

const (
	defaultCharsPerToken = 4
)

type Compactor interface {
	BeforeModelCall(ctx context.Context, a *Agent, history *[]ai.ModelMessage) error
	CompactToolResult(a *Agent, tr ai.ToolResultPart) ai.ToolResultPart
}

type CompactConfig struct {
	Micro MicroCompactConfig
	Auto  AutoCompactConfig
}

type MicroCompactConfig struct {
	Enabled          bool
	ThresholdChars   int
	KeepHeadChars    int
	KeepTailChars    int
	ReplacementLabel string
}

type AutoCompactConfig struct {
	Enabled             bool
	TriggerUsageRatio   float64
	TriggerRemainTokens int64
	MinHistoryMessages  int
	KeepRecentMessages  int
	CooldownTurns       int
	SummaryMaxTokens    int64
	DumpDir             string
	DumpFilename        string
}

type DefaultCompactor struct {
	Config CompactConfig

	turn            int
	lastCompactTurn int
}

func NewDefaultCompactor(cfg CompactConfig) *DefaultCompactor {
	if cfg.Micro.ThresholdChars <= 0 {
		cfg.Micro.ThresholdChars = 4000
	}
	if cfg.Micro.KeepHeadChars <= 0 {
		cfg.Micro.KeepHeadChars = 400
	}
	if cfg.Micro.KeepTailChars <= 0 {
		cfg.Micro.KeepTailChars = 300
	}
	if cfg.Micro.ReplacementLabel == "" {
		cfg.Micro.ReplacementLabel = "micro-compact"
	}
	if cfg.Auto.TriggerUsageRatio <= 0 {
		cfg.Auto.TriggerUsageRatio = 0.72
	}
	if cfg.Auto.MinHistoryMessages <= 0 {
		cfg.Auto.MinHistoryMessages = 14
	}
	if cfg.Auto.KeepRecentMessages <= 0 {
		cfg.Auto.KeepRecentMessages = 8
	}
	if cfg.Auto.CooldownTurns <= 0 {
		cfg.Auto.CooldownTurns = 3
	}
	if cfg.Auto.SummaryMaxTokens <= 0 {
		cfg.Auto.SummaryMaxTokens = 1200
	}
	return &DefaultCompactor{Config: cfg}
}

func (c *DefaultCompactor) BeforeModelCall(ctx context.Context, a *Agent, history *[]ai.ModelMessage) error {
	c.turn++
	if !c.Config.Auto.Enabled {
		return nil
	}
	if c.turn-c.lastCompactTurn <= c.Config.Auto.CooldownTurns {
		return nil
	}
	if len(*history) < c.Config.Auto.MinHistoryMessages {
		return nil
	}
	if !c.shouldAutoCompact(a, history) {
		return nil
	}

	keep := c.Config.Auto.KeepRecentMessages
	if keep >= len(*history) {
		return nil
	}
	pivot := len(*history) - keep
	oldSlice := (*history)[:pivot]
	newSlice := (*history)[pivot:]
	if len(oldSlice) == 0 {
		return nil
	}

	oldText := renderHistoryText(oldSlice)
	summary, err := c.summarize(ctx, a, oldText)
	if err != nil {
		return err
	}
	artifact := c.dumpAutoCompactArtifact(oldText, summary)

	summaryMsg := ai.ModelMessage{
		Role: ai.RoleUser,
		Parts: []ai.ContentPart{
			ai.TextPart{
				Text: fmt.Sprintf(
					"<auto-compact>\n%s\nartifact=%s\nsource_messages=%d\n</auto-compact>",
					strings.TrimSpace(summary),
					artifact,
					len(oldSlice),
				),
			},
		},
	}

	merged := make([]ai.ModelMessage, 0, 1+len(newSlice))
	merged = append(merged, summaryMsg)
	merged = append(merged, newSlice...)
	*history = merged
	c.lastCompactTurn = c.turn
	return nil
}

func (c *DefaultCompactor) CompactToolResult(_ *Agent, tr ai.ToolResultPart) ai.ToolResultPart {
	if !c.Config.Micro.Enabled {
		return tr
	}
	content := tr.Content
	if len(content) <= c.Config.Micro.ThresholdChars {
		return tr
	}
	head := content[:min(len(content), c.Config.Micro.KeepHeadChars)]
	tail := ""
	if c.Config.Micro.KeepTailChars > 0 && len(content) > c.Config.Micro.KeepHeadChars {
		start := max(len(content)-c.Config.Micro.KeepTailChars, c.Config.Micro.KeepHeadChars)
		tail = content[start:]
	}
	sum := sha256.Sum256([]byte(content))
	digest := hex.EncodeToString(sum[:8])
	placeholder := fmt.Sprintf(
		"[%s applied]\noriginal_chars=%d sha256_8=%s\n--- head ---\n%s\n--- tail ---\n%s",
		c.Config.Micro.ReplacementLabel,
		len(content),
		digest,
		head,
		tail,
	)
	tr.Content = placeholder
	return tr
}

func (c *DefaultCompactor) shouldAutoCompact(a *Agent, history *[]ai.ModelMessage) bool {
	if a.ContextUsageRatio >= c.Config.Auto.TriggerUsageRatio {
		return true
	}
	if c.Config.Auto.TriggerRemainTokens > 0 && a.ContextRemaining > 0 && a.ContextRemaining <= c.Config.Auto.TriggerRemainTokens {
		return true
	}
	estimatedTokens := estimateHistoryTokens(*history)
	if a.ModelContextSize > 0 {
		return float64(estimatedTokens)/float64(a.ModelContextSize) >= c.Config.Auto.TriggerUsageRatio
	}
	return false
}

func (c *DefaultCompactor) summarize(ctx context.Context, a *Agent, source string) (string, error) {
	system := "You are a precise conversation compressor for coding agents. Keep facts, decisions, constraints, tool outcomes, and pending tasks. Remove repetitive chatter."
	user := "Summarize the following conversation history into compact Chinese markdown.\n" +
		"Requirements:\n" +
		"- Keep factual details needed for future tool calls.\n" +
		"- Keep unresolved questions and TODOs.\n" +
		"- Keep file paths, command outcomes, and error signatures.\n" +
		"- Be concise but complete.\n\n" +
		"Conversation:\n" + source
	maxTokens := c.Config.Auto.SummaryMaxTokens
	req := &ai.Gen{
		Model:     a.Config.Model,
		System:    system,
		Messages:  []ai.ModelMessage{ai.UserText(user)},
		MaxTokens: &maxTokens,
	}
	out, err := a.provider.Generate(ctx, req)
	if err != nil {
		return "", err
	}
	if out == nil || strings.TrimSpace(out.Text) == "" {
		return "（auto-compact: 空摘要）", nil
	}
	return out.Text, nil
}

func (c *DefaultCompactor) dumpAutoCompactArtifact(source, summary string) string {
	cfg := c.Config.Auto
	if strings.TrimSpace(cfg.DumpDir) == "" || strings.TrimSpace(cfg.DumpFilename) == "" {
		return ""
	}
	_ = os.MkdirAll(cfg.DumpDir, 0o755)
	p := filepath.Join(cfg.DumpDir, cfg.DumpFilename)
	payload := map[string]any{
		"at":      time.Now().Format(time.RFC3339),
		"summary": summary,
		"source":  source,
	}
	bs, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return ""
	}
	if err := os.WriteFile(p, bs, 0o644); err != nil {
		return ""
	}
	return p
}

func renderHistoryText(msgs []ai.ModelMessage) string {
	var sb strings.Builder
	for i, m := range msgs {
		fmt.Fprintf(&sb, "## msg_%d role=%s\n", i, m.Role)
		for _, p := range m.Parts {
			switch v := p.(type) {
			case ai.TextPart:
				sb.WriteString(v.Text)
				sb.WriteString("\n")
			case ai.ToolCallPart:
				sb.WriteString(fmt.Sprintf("[tool_call] id=%s name=%s args=%s\n", v.ID, v.Name, string(v.Arguments)))
			case ai.ToolResultPart:
				sb.WriteString(fmt.Sprintf("[tool_result] id=%s error=%v\n%s\n", v.ToolCallID, v.IsError, v.Content))
			default:
				sb.WriteString("[part omitted]\n")
			}
		}
		sb.WriteString("\n")
	}
	return sb.String()
}

func estimateHistoryTokens(msgs []ai.ModelMessage) int64 {
	totalChars := 0
	for _, m := range msgs {
		for _, p := range m.Parts {
			switch v := p.(type) {
			case ai.TextPart:
				totalChars += len(v.Text)
			case ai.ToolCallPart:
				totalChars += len(v.Name) + len(v.ID) + len(v.Arguments)
			case ai.ToolResultPart:
				totalChars += len(v.Content) + len(v.ToolCallID)
			}
		}
	}
	return int64(totalChars/defaultCharsPerToken) + 1
}
