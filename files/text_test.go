package files

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestReadTextFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sample.txt")
	if err := os.WriteFile(p, []byte("hello\nworld\n"), 0o644); err != nil {
		t.Fatalf("Failed to write temp file: %v", err)
	}

	bs, err := ReadTextFile(p)
	if err != nil {
		t.Fatalf("Failed to read text file: %v", err)
	}
	if bs != "hello\nworld\n" {
		t.Fatalf("Unexpected file content: %q", bs)
	}
}

func TestReadTextLines(t *testing.T) {
	t.Run("read range in middle", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "sample.txt")
		if err := os.WriteFile(p, []byte("l1\nl2\nl3\nl4\n"), 0o644); err != nil {
			t.Fatalf("Failed to write temp file: %v", err)
		}

		lines, err := ReadTextLines(p, 2, 3)
		if err != nil {
			t.Fatalf("ReadTextLines returned error: %v", err)
		}
		want := []string{"l2", "l3"}
		if !reflect.DeepEqual(lines, want) {
			t.Fatalf("Unexpected lines: got=%v want=%v", lines, want)
		}
	})

	t.Run("to exceeds actual line count", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "sample.txt")
		if err := os.WriteFile(p, []byte("l1\nl2\nl3\n"), 0o644); err != nil {
			t.Fatalf("Failed to write temp file: %v", err)
		}

		lines, err := ReadTextLines(p, 2, 100)
		if err != nil {
			t.Fatalf("ReadTextLines returned error: %v", err)
		}
		want := []string{"l2", "l3"}
		if !reflect.DeepEqual(lines, want) {
			t.Fatalf("Unexpected lines: got=%v want=%v", lines, want)
		}
	})

	t.Run("from less than one is clamped to one", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "sample.txt")
		if err := os.WriteFile(p, []byte("l1\nl2\nl3\n"), 0o644); err != nil {
			t.Fatalf("Failed to write temp file: %v", err)
		}

		lines, err := ReadTextLines(p, 0, 2)
		if err != nil {
			t.Fatalf("ReadTextLines returned error: %v", err)
		}
		want := []string{"l1", "l2"}
		if !reflect.DeepEqual(lines, want) {
			t.Fatalf("Unexpected lines: got=%v want=%v", lines, want)
		}
	})

	t.Run("to less than from returns empty slice", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "sample.txt")
		if err := os.WriteFile(p, []byte("l1\nl2\nl3\n"), 0o644); err != nil {
			t.Fatalf("Failed to write temp file: %v", err)
		}

		lines, err := ReadTextLines(p, 3, 2)
		if err != nil {
			t.Fatalf("ReadTextLines returned error: %v", err)
		}
		if len(lines) != 0 {
			t.Fatalf("Expected empty result, got: %v", lines)
		}
	})

	t.Run("binary file returns error", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "sample.bin")
		if err := os.WriteFile(p, []byte{0x41, 0x00, 0x42}, 0o644); err != nil {
			t.Fatalf("Failed to write binary temp file: %v", err)
		}

		_, err := ReadTextLines(p, 1, 1)
		if err == nil {
			t.Fatalf("Expected error for binary file, got nil")
		}
		if err.Error() != "file is binary" {
			t.Fatalf("Unexpected error: %v", err)
		}
	})
}
