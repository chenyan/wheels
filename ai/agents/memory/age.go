package memory

import (
	"fmt"
	"time"
)

// MemoryAgeDays returns full days since mtime (floor). Future mtimes clamp to 0.
func MemoryAgeDays(mtime time.Time) int {
	d := int(time.Since(mtime).Hours() / 24)
	if d < 0 {
		return 0
	}
	return d
}

// MemoryAge returns a short English phrase ("today", "yesterday", "N days ago").
func MemoryAge(mtime time.Time) string {
	d := MemoryAgeDays(mtime)
	switch d {
	case 0:
		return "today"
	case 1:
		return "yesterday"
	default:
		return fmt.Sprintf("%d days ago", d)
	}
}

// MemoryFreshnessText returns a staleness caveat for memories older than ~1 day, or "" if fresh.
func MemoryFreshnessText(mtime time.Time) string {
	if MemoryAgeDays(mtime) <= 1 {
		return ""
	}
	d := MemoryAgeDays(mtime)
	return fmt.Sprintf(
		"This memory is %d days old. Memories are point-in-time observations, not live state — "+
			"claims about code behavior or file:line citations may be outdated. "+
			"Verify against current code before asserting as fact.",
		d,
	)
}

// MemoryFreshnessReminder wraps MemoryFreshnessText in system-reminder tags when non-empty.
func MemoryFreshnessReminder(mtime time.Time) string {
	t := MemoryFreshnessText(mtime)
	if t == "" {
		return ""
	}
	return "<system-reminder>" + t + "</system-reminder>\n"
}
