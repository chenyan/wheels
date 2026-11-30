package memory

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMemRoot(t *testing.T) {
	tmp := t.TempDir()
	root, err := MemRoot(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(root, string(filepath.Separator)) {
		t.Fatalf("MemRoot should end with separator: %q", root)
	}
	want := filepath.Join(tmp, ".agx", "memory") + string(filepath.Separator)
	if filepath.Clean(root) != filepath.Clean(want) {
		t.Fatalf("got %q want prefix %q", root, want)
	}
}

func TestMemEntrypoint(t *testing.T) {
	tmp := t.TempDir()
	ep, err := MemEntrypoint(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(ep) != EntrypointName {
		t.Fatalf("basename: %s", ep)
	}
}

func TestDailyLogPath(t *testing.T) {
	tmp := t.TempDir()
	d := time.Date(2026, 4, 9, 12, 0, 0, 0, time.UTC)
	p, err := DailyLogPath(tmp, d)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(p, filepath.Join("logs", "2026", "04", "2026-04-09.md")) {
		t.Fatalf("unexpected path: %s", p)
	}
}
