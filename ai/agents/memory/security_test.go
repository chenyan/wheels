package memory

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsUnderMemRoot(t *testing.T) {
	tmp := t.TempDir()
	mem, _ := MemRootClean(tmp)
	inside := filepath.Join(mem, "a.md")
	if !IsUnderMemRoot(tmp, inside) {
		t.Fatal("should be under")
	}
	outside := filepath.Join(tmp, "other", "x.md")
	if IsUnderMemRoot(tmp, outside) {
		t.Fatal("should not be under")
	}
}

func TestValidateMemKey_rejectsTraversal(t *testing.T) {
	tmp := t.TempDir()
	_, err := ValidateMemKey(tmp, "../evil.md")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestValidateMemWritePath_escape(t *testing.T) {
	tmp := t.TempDir()
	mem, err := MemRootClean(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(mem, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(tmp, "secret.txt")
	if _, err := ValidateMemWritePath(tmp, outside); err == nil {
		t.Fatal("expected error for path outside memory")
	}
}
