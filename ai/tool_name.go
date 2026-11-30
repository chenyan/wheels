package ai

import "strings"

// SanitizeToolName 去掉部分兼容层/API 在 function.name 上泄漏的标记（如 <tool_call>…），避免 ExecTool 映射失败。
func SanitizeToolName(name string) string {
	s := strings.TrimSpace(name)
	for {
		changed := false
		ls := strings.ToLower(s)
		for _, tag := range []string{"<tool_call>", "<tool>", "<invoke>"} {
			if len(ls) >= len(tag) && strings.HasPrefix(ls, tag) {
				s = strings.TrimSpace(s[len(tag):])
				changed = true
				ls = strings.ToLower(s)
			}
		}
		for _, tag := range []string{"</tool_call>", "</tool>", "</invoke>"} {
			if len(ls) >= len(tag) && strings.HasSuffix(ls, tag) {
				s = strings.TrimSpace(s[:len(s)-len(tag)])
				changed = true
				ls = strings.ToLower(s)
			}
		}
		if !changed {
			break
		}
	}
	return strings.TrimSpace(s)
}
