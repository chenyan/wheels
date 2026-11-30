package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestToolbox_ConcurrentIsolatedWorkdirsAndTodos(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()

	tbA := NewToolbox(ToolboxConfig{Workdir: dirA, MaxTodoItems: 20})
	tbB := NewToolbox(ToolboxConfig{Workdir: dirB, MaxTodoItems: 20})

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		raw, _ := json.Marshal(WriteFileInput{Path: "sub/a.txt", Content: "fromA"})
		if _, err := tbA.WriteFile(context.Background(), raw, nil); err != nil {
			t.Errorf("tbA WriteFile: %v", err)
		}
		todoRaw, _ := json.Marshal(TodoUpdateInput{
			Items: []TodoItem{{Content: "taskA", Status: InProgress, ActiveForm: "running A"}},
		})
		out, err := tbA.TodoUpdate(context.Background(), todoRaw, nil)
		if err != nil {
			t.Errorf("tbA TodoUpdate: %v", err)
		}
		if strings.Contains(out, "\x1b[") {
			t.Errorf("TodoUpdate must return plain text without ANSI codes: %q", out)
		}
	}()
	go func() {
		defer wg.Done()
		raw, _ := json.Marshal(WriteFileInput{Path: "sub/b.txt", Content: ""})
		if _, err := tbB.WriteFile(context.Background(), raw, nil); err != nil {
			t.Errorf("tbB WriteFile empty content: %v", err)
		}
		todoRaw, _ := json.Marshal(TodoUpdateInput{
			Items: []TodoItem{{Content: "taskB", Status: CompletedTodo, ActiveForm: "done B"}},
		})
		if _, err := tbB.TodoUpdate(context.Background(), todoRaw, nil); err != nil {
			t.Errorf("tbB TodoUpdate: %v", err)
		}
	}()
	wg.Wait()

	if _, err := os.Stat(filepath.Join(dirA, "sub", "a.txt")); err != nil {
		t.Fatalf("expected dirA/sub/a.txt: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dirB, "sub", "b.txt")); err != nil {
		t.Fatalf("expected empty file dirB/sub/b.txt: %v", err)
	}
	if !strings.Contains(tbA.Todos().Render(), "taskA") || strings.Contains(tbA.Todos().Render(), "taskB") {
		t.Fatalf("tbA todos leaked: %s", tbA.Todos().Render())
	}
	if !strings.Contains(tbB.Todos().Render(), "taskB") || strings.Contains(tbB.Todos().Render(), "taskA") {
		t.Fatalf("tbB todos leaked: %s", tbB.Todos().Render())
	}
}

func TestToolbox_BashRespectsContextCancel(t *testing.T) {
	tb := NewToolbox(ToolboxConfig{
		Workdir:          t.TempDir(),
		GracefulKillWait: 100 * time.Millisecond,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := tb.Bash(ctx, []byte(`{"command":"sleep 30"}`), nil)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("expected context deadline exceeded error")
	}
	if elapsed > 2*time.Second {
		t.Fatalf("bash cancellation took too long: %v", elapsed)
	}
}

func TestToolbox_OSRootBlocksSymlinkEscape(t *testing.T) {
	parent := t.TempDir()
	wd := filepath.Join(parent, "ws")
	if err := os.MkdirAll(wd, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(parent, "outside.txt")
	if err := os.WriteFile(outside, []byte("secret-outside\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(wd, "escape.txt")); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}

	tb := NewToolbox(ToolboxConfig{Workdir: wd})

	if _, err := tb.ReadFile(context.Background(), []byte(`{"path":"escape.txt"}`), nil); err == nil {
		t.Fatal("expected ReadFile to block symlink escape")
	}
	if _, err := tb.WriteFile(context.Background(), []byte(`{"path":"escape.txt","content":"pwn"}`), nil); err == nil {
		t.Fatal("expected WriteFile to block symlink escape")
	}
	if _, err := tb.EditFile(context.Background(), []byte(`{"path":"escape.txt","old_str":"secret","new_str":"x"}`), nil); err == nil {
		t.Fatal("expected EditFile to block symlink escape")
	}
	data, _ := os.ReadFile(outside)
	if string(data) != "secret-outside\n" {
		t.Fatalf("outside file modified via symlink: %q", string(data))
	}
}

func TestToolbox_EditFileUniqueMatchAndReplaceAllAndLongLineRead(t *testing.T) {
	wd := t.TempDir()
	tb := NewToolbox(ToolboxConfig{Workdir: wd})

	// Create new file inside nested dir via EditFile.
	createRaw, _ := json.Marshal(EditFileInput{Path: "nested/demo.txt", OldStr: "", NewStr: "foo\nbar\nfoo\n"})
	res, err := tb.EditFile(context.Background(), createRaw, nil)
	if err != nil || res != "Ok" {
		t.Fatalf("EditFile create failed: res=%q err=%v", res, err)
	}

	// Ambiguous match must fail when replace_all is false.
	ambigRaw, _ := json.Marshal(EditFileInput{Path: "nested/demo.txt", OldStr: "foo", NewStr: "baz"})
	if _, err := tb.EditFile(context.Background(), ambigRaw, nil); err == nil {
		t.Fatal("expected ambiguous match error")
	}

	// replace_all=true succeeds.
	allRaw, _ := json.Marshal(EditFileInput{Path: "nested/demo.txt", OldStr: "foo", NewStr: "baz", ReplaceAll: true})
	if _, err := tb.EditFile(context.Background(), allRaw, nil); err != nil {
		t.Fatalf("EditFile replace_all failed: %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(wd, "nested", "demo.txt"))
	if string(got) != "baz\nbar\nbaz\n" {
		t.Fatalf("unexpected edited content: %q", string(got))
	}

	// ReadFile handles > 128KB single line (exceeds old 64KB bufio.Scanner limit).
	longLine := strings.Repeat("L", 130*1024)
	if err := os.WriteFile(filepath.Join(wd, "long.txt"), []byte(longLine+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := tb.ReadFile(context.Background(), []byte(`{"path":"long.txt"}`), nil)
	if err != nil {
		t.Fatalf("ReadFile long line failed: %v", err)
	}
	if len(out) != len(longLine) {
		t.Fatalf("expected %d bytes, got %d", len(longLine), len(out))
	}
}

func TestToolbox_GrepAndGlobSkipGitAndBinary(t *testing.T) {
	wd := t.TempDir()
	_ = os.MkdirAll(filepath.Join(wd, ".git"), 0o755)
	_ = os.MkdirAll(filepath.Join(wd, "src"), 0o755)
	_ = os.WriteFile(filepath.Join(wd, ".git", "config"), []byte("NEEDLE_IN_GIT\n"), 0o644)
	_ = os.WriteFile(filepath.Join(wd, "src", "main.go"), []byte("package main\n// NEEDLE_HERE\n"), 0o644)
	_ = os.WriteFile(filepath.Join(wd, "src", "bin.dat"), []byte("NEEDLE\x00binary"), 0o644)

	tb := NewToolbox(ToolboxConfig{Workdir: wd})

	grepRaw, _ := json.Marshal(GrepInput{Pattern: "needle", CaseInsensitive: true})
	out, err := tb.Grep(context.Background(), grepRaw, nil)
	if err != nil {
		t.Fatalf("Grep failed: %v", err)
	}
	if !strings.Contains(out, "src/main.go:2:") || strings.Contains(out, ".git") || strings.Contains(out, "bin.dat") {
		t.Fatalf("unexpected grep output:\n%s", out)
	}

	globOut, err := tb.Glob(context.Background(), []byte(`{"pattern":"*"}`), nil)
	if err != nil {
		t.Fatalf("Glob failed: %v", err)
	}
	if strings.Contains(globOut, ".git") {
		t.Fatalf("glob should skip .git by default:\n%s", globOut)
	}
}

func TestToolbox_TUIInputHandlerAndTodoExactLimitAndSSHPortKey(t *testing.T) {
	var seen TUIInputInput
	tb := NewToolbox(ToolboxConfig{
		Workdir:      t.TempDir(),
		MaxTodoItems: 20,
		InputHandler: func(_ context.Context, in TUIInputInput) (string, error) {
			seen = in
			return "custom-answer", nil
		},
	})

	ans, err := tb.TUIInput(context.Background(), []byte(`{"type":"text","question":"Name?"}`), nil)
	if err != nil || ans != "custom-answer" || seen.Question != "Name?" {
		t.Fatalf("unexpected TUIInput result: ans=%q seen=%+v err=%v", ans, seen, err)
	}

	// Exactly 20 items should be allowed (fixes off-by-one >=).
	items := make([]TodoItem, 20)
	for i := range items {
		items[i] = TodoItem{Content: fmt.Sprintf("item %d", i), Status: PendingTodo, ActiveForm: "doing"}
	}
	todoRaw, _ := json.Marshal(TodoUpdateInput{Items: items})
	if _, err := tb.TodoUpdate(context.Background(), todoRaw, nil); err != nil {
		t.Fatalf("expected exactly 20 todo items to succeed, got %v", err)
	}

	// SSHManager distinguishes same host on different ports.
	mgr := NewSSHManager()
	k1, err := mgr.AddClient(SSHBashConfig{Host: "10.0.0.1", Port: 22, Username: "root", Password: "p"})
	if err != nil {
		t.Fatal(err)
	}
	k2, err := mgr.AddClient(SSHBashConfig{Host: "10.0.0.1", Port: 2222, Username: "root", Password: "p"})
	if err != nil {
		t.Fatal(err)
	}
	if k1 == k2 || mgr.ClientCount() != 2 {
		t.Fatalf("expected 2 distinct SSH keys for different ports, got k1=%q k2=%q count=%d", k1, k2, mgr.ClientCount())
	}
}
