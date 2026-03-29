package text

import "strings"

func CountLines(s string) int {
	s_ := strings.TrimSpace(s)
	if s_ == "" {
		return 0
	}
	lines := strings.Split(strings.TrimRight(s_, "\n"), "\n")
	return len(lines)
}
