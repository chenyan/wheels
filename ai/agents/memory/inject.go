package memory

import "strings"

// InjectMode controls how instructions vs MEMORY.md index are exposed to the host.
// Aligned with Claude Code: main session keeps behavioral text in the cached system
// area and injects the MEMORY.md index via user-context (see _docs/memdir_design.md §12).
type InjectMode int

const (
	// InjectSplit puts [BuildMemoryLines] in system and the MEMORY.md block in a separate
	// user message prepended once when conversation history is empty (agents.RunLoop).
	InjectSplit InjectMode = iota
	// InjectCombined appends full [BuildMemoryPrompt] (instructions + index) to system only.
	InjectCombined
)

// SyncConfig selects inject mode and prompt fragments for [Agent.SyncMemoryFromWorkdirWithConfig].
type SyncConfig struct {
	Mode   InjectMode
	Prompt PromptOptions
}

// DefaultSyncConfig uses InjectSplit and default prompt options (aligned with CC main session).
func DefaultSyncConfig() SyncConfig {
	return SyncConfig{
		Mode:   InjectSplit,
		Prompt: DefaultPromptOptions(),
	}
}

// ParseInjectMode returns InjectCombined for "combined", otherwise InjectSplit.
func ParseInjectMode(s string) InjectMode {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "combined", "merge", "all-in-system":
		return InjectCombined
	default:
		return InjectSplit
	}
}
