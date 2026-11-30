package agents

import (
	"encoding/json"
	"strings"

	"github.com/chenyan/wheels/ai"
	"github.com/chenyan/wheels/ai/agents/tools"
)

const (
	hitlTagOpen  = "<hitl>"
	hitlTagClose = "</hitl>"
)

// StripHitlMarkers 移除文本中所有 <hitl>...</hitl> 块（用于历史与界面展示）。
func StripHitlMarkers(s string) string {
	for {
		start := strings.Index(s, hitlTagOpen)
		if start < 0 {
			return s
		}
		rest := s[start+len(hitlTagOpen):]
		end := strings.Index(rest, hitlTagClose)
		if end < 0 {
			return s
		}
		endPos := start + len(hitlTagOpen) + end + len(hitlTagClose)
		before := strings.TrimRight(s[:start], " \t\r\n")
		after := strings.TrimLeft(s[endPos:], " \t\r\n")
		if before != "" && after != "" {
			s = before + "\n\n" + after
		} else {
			s = before + after
		}
	}
}

// ExtractHitlPayload 从助手文本中取出第一个 <hitl> 与 </hitl> 之间的 JSON（与 tui_input 载荷同形）。
func ExtractHitlPayload(s string) (json.RawMessage, bool) {
	_, after, ok := strings.Cut(s, hitlTagOpen)
	if !ok {
		return nil, false
	}
	rest := after
	before, _, ok0 := strings.Cut(rest, hitlTagClose)
	if !ok0 {
		return nil, false
	}
	inner := strings.TrimSpace(before)
	if inner == "" {
		return nil, false
	}
	return json.RawMessage(inner), true
}

func assistantMessageText(msg *ai.ModelMessage) string {
	if msg == nil {
		return ""
	}
	var b strings.Builder
	for _, p := range msg.Parts {
		if t, ok := p.(ai.TextPart); ok {
			b.WriteString(t.Text)
		}
	}
	return b.String()
}

func stripHitlFromAssistantMessage(msg *ai.ModelMessage) {
	if msg == nil || msg.Role != ai.RoleAssistant {
		return
	}
	for i := range msg.Parts {
		if t, ok := msg.Parts[i].(ai.TextPart); ok {
			t.Text = StripHitlMarkers(t.Text)
			msg.Parts[i] = t
		}
	}
}

func stripHitlFromLastAssistant(history *[]ai.ModelMessage) {
	msgs := *history
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == ai.RoleAssistant {
			stripHitlFromAssistantMessage(&msgs[i])
			return
		}
	}
}

// TryHitlMarker 解析首个 hitl JSON 并校验是否与 tui_input 载荷一致。
func TryHitlMarker(assistantText string) (tools.TUIInputInput, bool) {
	raw, ok := ExtractHitlPayload(assistantText)
	if !ok {
		return tools.TUIInputInput{}, false
	}
	var in tools.TUIInputInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return tools.TUIInputInput{}, false
	}
	if err := tools.ValidateTUIInputInput(&in); err != nil {
		return tools.TUIInputInput{}, false
	}
	return in, true
}

// HitlMarkerExample 写入系统提示时可引用，说明文本兜底格式。
const HitlMarkerExample = `<hitl>{"type":"confirm","question":"是否继续？"}</hitl>`
