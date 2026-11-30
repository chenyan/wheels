package memory

import (
	"strings"
	"testing"
)

func TestBuildMemoryLines(t *testing.T) {
	tmp := t.TempDir()
	s, err := BuildMemoryLines(tmp, DefaultPromptOptions())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s, ".agx") || !strings.Contains(s, "memory") {
		t.Fatal(s)
	}
	if !strings.Contains(s, DirExistsGuidance) {
		t.Fatal("missing guidance")
	}
}

func TestBuildMemoryPrompt_emptyIndex(t *testing.T) {
	tmp := t.TempDir()
	s, err := BuildMemoryPrompt(tmp, DefaultPromptOptions())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s, "currently empty") {
		t.Fatal(s)
	}
}
