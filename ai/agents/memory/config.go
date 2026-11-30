package memory

import (
	"os"
	"strings"
)

const envDisableMemory = "AGX_DISABLE_MEMORY"

// MemoryEnabled reports whether the agx memory feature should be active.
// AGX_DISABLE_MEMORY=1/true/yes/on disables; unset or falsey enables (default on).
// Hosts may combine this with agx.yaml memory.enabled (env overrides file per design).
func MemoryEnabled() bool {
	v := strings.TrimSpace(os.Getenv(envDisableMemory))
	if v == "" {
		return true
	}
	switch strings.ToLower(v) {
	case "1", "true", "yes", "on":
		return false
	default:
		return true
	}
}
