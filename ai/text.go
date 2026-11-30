package ai

import "unicode/utf8"

// TruncateRunes 返回最多包含 maxRunes 个 Unicode 码点的前缀；maxRunes <= 0 时返回空串。
func TruncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	count := 0
	for i := range s {
		if count == maxRunes {
			return s[:i]
		}
		count++
	}
	return s
}

// TruncateTailRunes 返回最多包含 maxRunes 个 Unicode 码点的后缀；maxRunes <= 0 时返回空串。
func TruncateTailRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	total := utf8.RuneCountInString(s)
	if total <= maxRunes {
		return s
	}
	skip := total - maxRunes
	seen := 0
	for i := range s {
		if seen == skip {
			return s[i:]
		}
		seen++
	}
	return ""
}

// TruncateBytesUTF8 在不超过 maxBytes 字节的前提下截断前缀，且保证不在多字节 UTF-8 字符中间切断。
func TruncateBytesUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	end := maxBytes
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end]
}

// TruncateTailBytesUTF8 在不超过 maxBytes 字节的前提下截断后缀，且保证不在多字节 UTF-8 字符中间切断。
func TruncateTailBytesUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	start := len(s) - maxBytes
	for start < len(s) && !utf8.RuneStart(s[start]) {
		start++
	}
	return s[start:]
}
