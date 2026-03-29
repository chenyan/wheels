package files

import (
	"testing"
)

func TestSafePath(t *testing.T) {
	rel, err := SafePath("test.txt", ".")
	if err != nil {
		t.Fatalf("Failed to get safe path: %v", err)
	}
	if rel != "test.txt" {
		t.Fatalf("Unexpected relative path: %s", rel)
	}

	rel, err = SafePath("../../test.txt", ".")
	if err == nil {
		t.Fatalf("Expected path traversal to fail, got: %s", rel)
	}
}
