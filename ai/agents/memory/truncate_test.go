package memory

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTruncateEntrypointContent_noTruncation(t *testing.T) {
	in := "# hello\n\n- [a](b.md) — x"
	got := TruncateEntrypointContent(in)
	if got.WasLineTruncated || got.WasByteTruncated {
		t.Fatal("unexpected truncation")
	}
	if !strings.Contains(got.Content, "hello") {
		t.Fatal(got.Content)
	}
}

func TestTruncateEntrypointContent_lineCap(t *testing.T) {
	var lines []string
	for i := 0; i < MaxEntrypointLines+10; i++ {
		lines = append(lines, "x")
	}
	in := strings.Join(lines, "\n")
	got := TruncateEntrypointContent(in)
	if !got.WasLineTruncated {
		t.Fatal("expected line truncation")
	}
	if !strings.Contains(got.Content, "WARNING") {
		t.Fatal(got.Content)
	}
}

func TestTruncateEntrypointContent_emptyAndUTF8ByteCap(t *testing.T) {
	empty := TruncateEntrypointContent("   ")
	if empty.LineCount != 0 || empty.ByteCount != 0 {
		t.Fatalf("expected 0 lines/bytes for empty content, got %+v", empty)
	}
	// Single very long Chinese line exceeding MaxEntrypointBytes.
	longLine := strings.Repeat("中", MaxEntrypointBytes)
	got := TruncateEntrypointContent(longLine)
	if !got.WasByteTruncated {
		t.Fatal("expected byte truncation")
	}
	if !utf8.ValidString(got.Content) {
		t.Fatal("truncated content contains invalid UTF-8")
	}
}
