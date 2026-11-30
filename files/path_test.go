package files

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSafePath(t *testing.T) {
	got, err := SafePath("test.txt", ".")
	if err != nil {
		t.Fatalf("Failed to get safe path: %v", err)
	}
	want, _ := filepath.Abs("test.txt")
	if got != want {
		t.Fatalf("Unexpected safe path: got %s, want %s", got, want)
	}

	got, err = SafePath("../../test.txt", ".")
	if err == nil {
		t.Fatalf("Expected path traversal to fail, got: %s", got)
	}
}

func TestSafePathAbsoluteInputPreserved(t *testing.T) {
	absInput, _ := filepath.Abs("test.txt")
	got, err := SafePath(absInput, "/")
	if err != nil {
		t.Fatalf("Failed to get safe path for absolute input: %v", err)
	}
	if got != absInput {
		t.Fatalf("Unexpected safe path: got %s, want %s", got, absInput)
	}
}

func TestSafePathAbsolutePathWithinDir(t *testing.T) {
	base := t.TempDir()
	sub := filepath.Join(base, "nested")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	target := filepath.Join(sub, "a.txt")

	got, err := SafePath(target, base)
	if err != nil {
		t.Fatalf("SafePath should allow absolute path within dir: %v", err)
	}
	if got != target {
		t.Fatalf("Unexpected safe path: got %s, want %s", got, target)
	}
}

func TestSafePathAbsolutePathOutsideDir(t *testing.T) {
	base := t.TempDir()
	other := t.TempDir()
	target := filepath.Join(other, "a.txt")

	got, err := SafePath(target, base)
	if err == nil {
		t.Fatalf("Expected outside absolute path to fail, got: %s", got)
	}
}
