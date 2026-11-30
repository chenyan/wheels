package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiffApply_RejectsPathTraversal(t *testing.T) {
	oldWD := Workdir
	defer func() { Workdir = oldWD }()

	parent := t.TempDir()
	wd := filepath.Join(parent, "work")
	if err := os.MkdirAll(wd, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(parent, "secret.txt")
	if err := os.WriteFile(outside, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	Workdir = wd

	patch := `--- a/../secret.txt
+++ b/../secret.txt
@@ -1 +1 @@
-old
+hacked
`
	raw, _ := json.Marshal(DiffApplyInput{Path: "../secret.txt", Diff: patch})
	if _, err := DiffApply(context.Background(), raw, nil); err == nil {
		t.Fatal("expected path traversal to be rejected")
	}
	data, _ := os.ReadFile(outside)
	if string(data) != "old\n" {
		t.Fatalf("outside file was modified: %q", string(data))
	}
}

func TestDiffApply_AppliesInsideWorkdirAndPreservesMode(t *testing.T) {
	oldWD := Workdir
	defer func() { Workdir = oldWD }()

	wd := t.TempDir()
	Workdir = wd
	target := filepath.Join(wd, "run.sh")
	if err := os.WriteFile(target, []byte("echo old\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	patch := `diff --git a/run.sh b/run.sh
--- a/run.sh
+++ b/run.sh
@@ -1 +1 @@
-echo old
+echo new
`
	raw, _ := json.Marshal(DiffApplyInput{Path: "run.sh", Diff: patch})
	res, err := DiffApply(context.Background(), raw, nil)
	if err != nil {
		t.Fatalf("DiffApply failed: %v", err)
	}
	if res != "Ok" {
		t.Fatalf("unexpected res: %q", res)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "echo new\n" {
		t.Fatalf("unexpected file content: %q", string(got))
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o100 == 0 {
		t.Fatalf("expected executable bit preserved, got %v", info.Mode().Perm())
	}
}

func TestDiffApply_EmptyDiffMessage(t *testing.T) {
	oldWD := Workdir
	defer func() { Workdir = oldWD }()

	wd := t.TempDir()
	Workdir = wd
	if err := os.WriteFile(filepath.Join(wd, "a.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(DiffApplyInput{Path: "a.txt", Diff: ""})
	_, err := DiffApply(context.Background(), raw, nil)
	if err == nil || !strings.Contains(err.Error(), "no file patches") {
		t.Fatalf("expected no file patches error, got %v", err)
	}
}
