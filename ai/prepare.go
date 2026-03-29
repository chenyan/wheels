package ai

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Prepare 将 Gen 规范为「system 字符串 + 不含 RoleSystem 的 messages」。
// 规则：Gen.System 优先；否则拼接消息中 RoleSystem 的文本。
// Prompt 仅在 Messages 为空时展开为单条 UserText。
func Prepare(req *Gen) (system string, messages []ModelMessage, err error) {
	if req == nil {
		return "", nil, errors.New("ai: nil Gen")
	}
	if req.Model == "" {
		return "", nil, errors.New("ai: empty Model")
	}

	msgs := req.Messages
	if len(msgs) == 0 && strings.TrimSpace(req.Prompt) != "" {
		msgs = []ModelMessage{UserText(req.Prompt)}
	}
	if len(msgs) == 0 {
		return "", nil, errors.New("ai: no messages and empty Prompt")
	}

	system = strings.TrimSpace(req.System)
	var sysParts []string
	var out []ModelMessage
	for _, m := range msgs {
		if m.Role == RoleSystem {
			t := strings.TrimSpace(textFromParts(m.Parts))
			if t != "" {
				sysParts = append(sysParts, t)
			}
			continue
		}
		out = append(out, m)
	}
	if system == "" && len(sysParts) > 0 {
		system = strings.Join(sysParts, "\n\n")
	}
	return system, out, nil
}

func textFromParts(parts []ContentPart) string {
	var b strings.Builder
	for _, p := range parts {
		if t, ok := p.(TextPart); ok {
			b.WriteString(t.Text)
		}
	}
	return b.String()
}

// ValidateTools 检查工具定义 JSON 能否解析（可选在测试或入口调用）。
func ValidateTools(tools []ToolDef) error {
	for i, t := range tools {
		if t.Name == "" {
			return fmt.Errorf("ai: Tools[%d] empty Name", i)
		}
		if len(t.Parameters) > 0 {
			var v any
			if err := json.Unmarshal(t.Parameters, &v); err != nil {
				return fmt.Errorf("ai: Tools[%d] Parameters: %w", i, err)
			}
		}
	}
	return nil
}
