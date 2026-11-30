package memory

import (
	"os"
	"testing"
)

func TestMemoryEnabled(t *testing.T) {
	t.Setenv(envDisableMemory, "")
	if !MemoryEnabled() {
		t.Fatal("default should enable")
	}
	t.Setenv(envDisableMemory, "1")
	if MemoryEnabled() {
		t.Fatal("1 should disable")
	}
	t.Setenv(envDisableMemory, "0")
	if !MemoryEnabled() {
		t.Fatal("0 should not disable via this env (only truthy disable)")
	}
	_ = os.Unsetenv(envDisableMemory)
}
