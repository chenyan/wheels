package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGlob_UsesWorkdirWhenPathOmitted(t *testing.T) {
	oldWD := Workdir
	defer func() { Workdir = oldWD }()

	wd := t.TempDir()
	Workdir = wd
	sub := filepath.Join(wd, "nested")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "unique_glob_marker.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	raw, _ := json.Marshal(GlobInput{Pattern: "*.txt"})
	out, err := Glob(context.Background(), raw, nil)
	if err != nil {
		t.Fatalf("Glob failed: %v", err)
	}
	want := filepath.Join("nested", "unique_glob_marker.txt")
	if strings.TrimSpace(out) != want {
		t.Fatalf("expected %q, got %q", want, out)
	}
}

func TestGlob_RejectsTraversalPath(t *testing.T) {
	oldWD := Workdir
	defer func() { Workdir = oldWD }()

	Workdir = t.TempDir()
	raw, _ := json.Marshal(GlobInput{Pattern: "*", Path: ".."})
	if _, err := Glob(context.Background(), raw, nil); err == nil {
		t.Fatal("expected traversal path to fail")
	}
}
