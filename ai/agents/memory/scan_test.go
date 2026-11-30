package memory

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanMemoryFiles(t *testing.T) {
	tmp := t.TempDir()
	mem := filepath.Join(tmp, ".agx", "memory")
	if err := os.MkdirAll(mem, 0o755); err != nil {
		t.Fatal(err)
	}
	md := `---
name: Test
description: hello
type: user
---
body
`
	if err := os.WriteFile(filepath.Join(mem, "topic.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mem, EntrypointName), []byte("# index\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hs, err := ScanMemoryFiles(mem)
	if err != nil {
		t.Fatal(err)
	}
	if len(hs) != 1 {
		t.Fatalf("got %d headers", len(hs))
	}
	if hs[0].Filename != "topic.md" || hs[0].Description != "hello" || hs[0].Type != TypeUser {
		t.Fatalf("%+v", hs[0])
	}
	man := FormatManifest(hs)
	if !strings.Contains(man, "topic.md") || !strings.Contains(man, "[user]") {
		t.Fatal(man)
	}
}
