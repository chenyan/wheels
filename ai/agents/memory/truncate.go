package memory

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	// MaxEntrypointLines caps MEMORY.md line count when injecting into context.
	MaxEntrypointLines = 200
	// MaxEntrypointBytes caps MEMORY.md size (long-line index guardrail).
	MaxEntrypointBytes = 25_000
)

// EntrypointTruncation is the result of truncating MEMORY.md for context injection.
type EntrypointTruncation struct {
	Content           string
	LineCount         int
	ByteCount         int
	WasLineTruncated  bool
	WasByteTruncated  bool
}

func truncateEntrypointBody(raw string) (truncated string, lineCount int, byteCount int, wasLineTruncated bool, wasByteTruncated bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", 0, 0, false, false
	}
	contentLines := strings.Split(trimmed, "\n")
	lineCount = len(contentLines)
	byteCount = len(trimmed)

	wasLineTruncated = lineCount > MaxEntrypointLines
	// Use original byte length — long lines are what the byte cap targets (memdir).
	wasByteTruncated = byteCount > MaxEntrypointBytes

	if !wasLineTruncated && !wasByteTruncated {
		return trimmed, lineCount, byteCount, false, false
	}

	truncated = trimmed
	if wasLineTruncated {
		truncated = strings.Join(contentLines[:MaxEntrypointLines], "\n")
	}

	tb := []byte(truncated)
	if len(tb) > MaxEntrypointBytes {
		prefix := tb[:MaxEntrypointBytes]
		cut := bytes.LastIndexByte(prefix, '\n')
		if cut <= 0 {
			end := MaxEntrypointBytes
			for end > 0 && !utf8.RuneStart(tb[end]) {
				end--
			}
			truncated = string(tb[:end])
		} else {
			truncated = string(tb[:cut])
		}
	}
	return truncated, lineCount, byteCount, wasLineTruncated, wasByteTruncated
}

// TruncateEntrypointContent trims and applies line then byte caps, appending a WARNING line.
// Logic matches claude-code memdir truncateEntrypointContent.
func TruncateEntrypointContent(raw string) EntrypointTruncation {
	truncated, lineCount, byteCount, wasLineTruncated, wasByteTruncated := truncateEntrypointBody(raw)
	if !wasLineTruncated && !wasByteTruncated {
		return EntrypointTruncation{
			Content:          truncated,
			LineCount:        lineCount,
			ByteCount:        byteCount,
			WasLineTruncated: false,
			WasByteTruncated: false,
		}
	}

	var reason string
	switch {
	case wasByteTruncated && !wasLineTruncated:
		reason = fmt.Sprintf("%d bytes (limit: %d) — index entries are too long", byteCount, MaxEntrypointBytes)
	case wasLineTruncated && !wasByteTruncated:
		reason = fmt.Sprintf("%d lines (limit: %d)", lineCount, MaxEntrypointLines)
	default:
		reason = fmt.Sprintf("%d lines and %d bytes", lineCount, byteCount)
	}

	warning := fmt.Sprintf(
		"\n\n> WARNING: %s is %s. Only part of it was loaded. Keep index entries to one line under ~200 chars; move detail into topic files.",
		EntrypointName,
		reason,
	)

	return EntrypointTruncation{
		Content:          truncated + warning,
		LineCount:        lineCount,
		ByteCount:        byteCount,
		WasLineTruncated: wasLineTruncated,
		WasByteTruncated: wasByteTruncated,
	}
}
