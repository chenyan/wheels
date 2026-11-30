package memory

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestLoadDreamConfigFromEnv(t *testing.T) {
	t.Setenv("AGX_DISABLE_MEMORY", "")
	t.Setenv(envAutoDreamEnabled, "true")
	t.Setenv(envAutoDreamMinHours, "12")
	t.Setenv(envAutoDreamMinSessions, "3")
	t.Setenv(envAutoDreamScanIntervalMinutes, "2")
	cfg := LoadDreamConfigFromEnv()
	if !cfg.Enabled {
		t.Fatal("enabled should be true")
	}
	if cfg.MinHours != 12*time.Hour {
		t.Fatalf("MinHours=%v", cfg.MinHours)
	}
	if cfg.MinSessions != 3 {
		t.Fatalf("MinSessions=%d", cfg.MinSessions)
	}
	if cfg.ScanInterval != 2*time.Minute {
		t.Fatalf("ScanInterval=%v", cfg.ScanInterval)
	}
}

func TestRunDreamConsolidation_PruneAndDedupe(t *testing.T) {
	tmp := t.TempDir()
	if err := EnsureMemoryDir(tmp); err != nil {
		t.Fatal(err)
	}
	root, err := MemRootClean(tmp)
	if err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(root, "keep.md")
	if err := os.WriteFile(keep, []byte("---\nname: Keep\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	entrypoint, err := MemEntrypoint(tmp)
	if err != nil {
		t.Fatal(err)
	}
	raw := strings.Join([]string{
		"- [Keep](keep.md) — keep this",
		"- [Dup](keep.md) — duplicate should be removed",
		"- [Missing](missing.md) — should be removed",
		"",
	}, "\n")
	if err := os.WriteFile(entrypoint, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	n, err := runDreamConsolidation(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("files touched=%d", n)
	}
	out, err := os.ReadFile(entrypoint)
	if err != nil {
		t.Fatal(err)
	}
	got := string(out)
	if strings.Count(got, "(keep.md)") != 1 {
		t.Fatalf("expected one keep entry:\n%s", got)
	}
	if strings.Contains(got, "(missing.md)") {
		t.Fatalf("missing entry should be pruned:\n%s", got)
	}
}

func TestRunDreamConsolidation_NoWarningWrittenBackAndPreservesLinkUTF8(t *testing.T) {
	tmp := t.TempDir()
	if err := EnsureMemoryDir(tmp); err != nil {
		t.Fatal(err)
	}
	root, _ := MemRootClean(tmp)
	var lines []string
	for i := 0; i < MaxEntrypointLines+5; i++ {
		name := fmt.Sprintf("f%03d.md", i)
		_ = os.WriteFile(filepath.Join(root, name), []byte("---\nname: x\n---\n"), 0o644)
		lines = append(lines, fmt.Sprintf("- [中文标题%03d](%s) — %s", i, name, strings.Repeat("很长的中文描述", 30)))
	}
	ep, _ := MemEntrypoint(tmp)
	if err := os.WriteFile(ep, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := runDreamConsolidation(tmp); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(ep)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	if strings.Contains(got, "> WARNING:") {
		t.Fatalf("MEMORY.md on disk must not contain WARNING banner:\n%s", got[:min(len(got), 500)])
	}
	if !utf8.ValidString(got) {
		t.Fatal("MEMORY.md contains invalid UTF-8 after consolidation")
	}
	for _, ln := range strings.Split(strings.TrimSpace(got), "\n") {
		if parseIndexPath(ln) == "" {
			t.Fatalf("link broken by line cap: %q", ln)
		}
	}
}

func TestDreamLock_AtomicAcquireAndReleaseAllowsReacquire(t *testing.T) {
	tmp := t.TempDir()
	now := time.Now()

	_, ok1, err := TryAcquireConsolidationLock(tmp, now)
	if err != nil || !ok1 {
		t.Fatalf("first acquire failed: ok=%v err=%v", ok1, err)
	}
	// Second concurrent acquire while held by live current PID must fail.
	_, ok2, err := TryAcquireConsolidationLock(tmp, now)
	if err != nil || ok2 {
		t.Fatalf("second acquire should be blocked while active: ok=%v err=%v", ok2, err)
	}
	// After release, re-acquire immediately succeeds (no 1h self-blocking!).
	if err := ReleaseConsolidationLock(tmp, now); err != nil {
		t.Fatalf("ReleaseConsolidationLock failed: %v", err)
	}
	_, ok3, err := TryAcquireConsolidationLock(tmp, now.Add(time.Second))
	if err != nil || !ok3 {
		t.Fatalf("re-acquire after release should succeed: ok=%v err=%v", ok3, err)
	}
	_ = ReleaseConsolidationLock(tmp, now.Add(time.Second))
}
