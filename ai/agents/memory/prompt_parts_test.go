package memory

import (
	"strings"
	"testing"
)

func TestBuildMemoryParts_splitShape(t *testing.T) {
	tmp := t.TempDir()
	inst, idx, err := BuildMemoryParts(tmp, DefaultPromptOptions())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(inst, "Types of memory") {
		t.Fatal(inst)
	}
	if !strings.Contains(idx, "Contents of ") || !strings.Contains(idx, EntrypointName) {
		t.Fatalf("index block: %s", idx)
	}
}

func TestParseInjectMode(t *testing.T) {
	if ParseInjectMode("combined") != InjectCombined {
		t.Fatal()
	}
	if ParseInjectMode("split") != InjectSplit {
		t.Fatal()
	}
	if ParseInjectMode("") != InjectSplit {
		t.Fatal()
	}
}
