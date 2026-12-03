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
	"sync"
	"time"
	"unicode/utf8"

	"github.com/chenyan/wheels/ai"
)

const (
	defaultCharsPerToken        = 4
	defaultImageEstimateTokens  = 1000
	defaultCompactMaxSourceChar = 120000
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
	MaxSourceChars      int
	DumpDir             string
	DumpFilename        string
}

type DefaultCompactor struct {
	Config CompactConfig

	mu              sync.Mutex
	turn            int
	lastCompactTurn int
}

// Reset 重置轮次与冷却计数（例如 ResetHistory 后调用）。
func (c *DefaultCompactor) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.turn = 0
	c.lastCompactTurn = 0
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
	if cfg.Auto.MaxSourceChars <= 0 {
		cfg.Auto.MaxSourceChars = defaultCompactMaxSourceChar
	}
	return &DefaultCompactor{Config: cfg}
}

func (c *DefaultCompactor) BeforeModelCall(ctx context.Context, a *Agent, history *[]ai.ModelMessage) error {
	c.mu.Lock()
	c.turn++
	curTurn := c.turn
	inCooldown := c.lastCompactTurn > 0 && curTurn-c.lastCompactTurn <= c.Config.Auto.CooldownTurns
	c.mu.Unlock()

	if !c.Config.Auto.Enabled {
		return nil
	}
	if inCooldown {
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
	pivot := safeCompactPivot(*history, len(*history)-keep)
	if pivot <= 0 || pivot >= len(*history) {
		return nil
	}
	oldSlice := (*history)[:pivot]
	newSlice := (*history)[pivot:]
	if len(oldSlice) == 0 {
		return nil
	}

	oldText := renderHistoryText(oldSlice)
	summaryInput := oldText
	if maxChars := c.Config.Auto.MaxSourceChars; maxChars > 0 && utf8.RuneCountInString(summaryInput) > maxChars {
		half := maxChars / 2
		summaryInput = ai.TruncateRunes(summaryInput, half) +
			"\n\n... (middle history omitted for compaction budget) ...\n\n" +
			ai.TruncateTailRunes(summaryInput, maxChars-half)
	}
	summary, err := c.summarize(ctx, a, summaryInput)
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

	merged := make([]ai.ModelMessage, 0, 2+len(newSlice))
	merged = append(merged, summaryMsg)
	if len(newSlice) > 0 && newSlice[0].Role == ai.RoleUser {
		merged = append(merged, ai.ModelMessage{
			Role: ai.RoleAssistant,
			Parts: []ai.ContentPart{
				ai.TextPart{Text: "Understood. Continuing from the compacted context above."},
			},
		})
	}
	merged = append(merged, newSlice...)
	*history = merged
	a.setEstimatedContextUsage(estimateRequestTokens(a, merged))
	c.mu.Lock()
	c.lastCompactTurn = curTurn
	c.mu.Unlock()
	return nil
}

func isToolResultMessage(m ai.ModelMessage) bool {
	if m.Role == ai.RoleTool {
		return true
	}
	for _, p := range m.Parts {
		if _, ok := p.(ai.ToolResultPart); ok {
			return true
		}
	}
	return false
}

func hasToolCallPart(m ai.ModelMessage) bool {
	for _, p := range m.Parts {
		if _, ok := p.(ai.ToolCallPart); ok {
			return true
		}
	}
	return false
}

// safeCompactPivot 在 desired 附近寻找不会破坏 tool_call / tool_result 配对的安全切分点。
// 保证 msgs[pivot] 不是 tool_result，且 msgs[pivot-1] 不是带 tool_call 的 assistant 消息。
func safeCompactPivot(msgs []ai.ModelMessage, desired int) int {
	isSafe := func(p int) bool {
		if p <= 0 || p >= len(msgs) {
			return false
		}
		if isToolResultMessage(msgs[p]) {
			return false
		}
		if hasToolCallPart(msgs[p-1]) {
			return false
		}
		return true
	}
	for p := desired; p > 0; p-- {
		if isSafe(p) {
			return p
		}
	}
	for p := desired + 1; p < len(msgs); p++ {
		if isSafe(p) {
			return p
		}
	}
	return 0
}

func (c *DefaultCompactor) CompactToolResult(_ *Agent, tr ai.ToolResultPart) ai.ToolResultPart {
	if !c.Config.Micro.Enabled {
		return tr
	}
	content := tr.Content
	runeLen := utf8.RuneCountInString(content)
	if runeLen <= c.Config.Micro.ThresholdChars {
		return tr
	}
	head := ai.TruncateRunes(content, min(runeLen, c.Config.Micro.KeepHeadChars))
	tail := ""
	if c.Config.Micro.KeepTailChars > 0 && runeLen > c.Config.Micro.KeepHeadChars {
		tailCount := min(c.Config.Micro.KeepTailChars, runeLen-c.Config.Micro.KeepHeadChars)
		tail = ai.TruncateTailRunes(content, tailCount)
	}
	sum := sha256.Sum256([]byte(content))
	digest := hex.EncodeToString(sum[:8])
	placeholder := fmt.Sprintf(
		"[%s applied]\noriginal_chars=%d sha256_8=%s\n--- head ---\n%s\n--- tail ---\n%s",
		c.Config.Micro.ReplacementLabel,
		runeLen,
		digest,
		head,
		tail,
	)
	tr.Content = placeholder
	return tr
}

func (c *DefaultCompactor) shouldAutoCompact(a *Agent, history *[]ai.ModelMessage) bool {
	snap := a.UsageSnapshot()
	if snap.ContextUsageRatio >= c.Config.Auto.TriggerUsageRatio {
		return true
	}
	if c.Config.Auto.TriggerRemainTokens > 0 && snap.ContextUsage > 0 && snap.ModelContextSize > 0 && snap.ContextRemaining <= c.Config.Auto.TriggerRemainTokens {
		return true
	}
	if snap.ModelContextSize > 0 {
		estimatedTokens := estimateRequestTokens(a, *history)
		return float64(estimatedTokens)/float64(snap.ModelContextSize) >= c.Config.Auto.TriggerUsageRatio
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
	if out != nil {
		a.addSideUsageCtx(ctx, a.Config.Model, out.Usage)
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

func estimateTextTokens(s string) int64 {
	if s == "" {
		return 0
	}
	var asciiBytes int64
	var nonASCIIRunes int64
	for _, r := range s {
		if r < utf8.RuneSelf {
			asciiBytes++
		} else {
			nonASCIIRunes++
		}
	}
	// ASCII 按约 4 字符/token，非 ASCII（如中文/CJK）按约 1.5 token/字符估算，避免中文严重低估。
	return asciiBytes/defaultCharsPerToken + (nonASCIIRunes*3+1)/2
}

func estimateHistoryTokens(msgs []ai.ModelMessage) int64 {
	var total int64
	for _, m := range msgs {
		total += 4 // 每条消息基础角色/结构开销
		for _, p := range m.Parts {
			switch v := p.(type) {
			case ai.TextPart:
				total += estimateTextTokens(v.Text)
			case ai.ThinkingPart:
				total += estimateTextTokens(v.Thinking)
			case ai.ImagePart:
				total += defaultImageEstimateTokens
			case ai.ToolCallPart:
				total += estimateTextTokens(v.Name) + estimateTextTokens(v.ID) + estimateTextTokens(string(v.Arguments))
			case ai.ToolResultPart:
				total += estimateTextTokens(v.Content) + estimateTextTokens(v.ToolCallID)
			}
		}
	}
	if total == 0 {
		return 1
	}
	return total
}

func estimateRequestTokens(a *Agent, msgs []ai.ModelMessage) int64 {
	total := estimateHistoryTokens(msgs)
	if a == nil {
		return total
	}
	total += estimateTextTokens(a.Config.Prompt)
	total += estimateTextTokens(a.memorySystemMemory)
	for _, td := range a.toolDefs {
		total += estimateTextTokens(td.Name) + estimateTextTokens(td.Description) + estimateTextTokens(string(td.Parameters)) + 8
	}
	return total
}
