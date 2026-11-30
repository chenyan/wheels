package memory

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureMemoryDir_CreatesEntrypoint(t *testing.T) {
	tmp := t.TempDir()
	if err := EnsureMemoryDir(tmp); err != nil {
		t.Fatal(err)
	}
	ep, err := MemEntrypoint(tmp)
	if err != nil {
		t.Fatal(err)
	}
	bs, err := os.ReadFile(ep)
	if err != nil {
		t.Fatal(err)
	}
	if string(bs) != "" {
		t.Fatalf("expected empty bootstrap entrypoint, got %q", string(bs))
	}
}

func TestEnsureMemoryDir_DoesNotOverwriteEntrypoint(t *testing.T) {
	tmp := t.TempDir()
	ep, err := MemEntrypoint(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(ep), 0o755); err != nil {
		t.Fatal(err)
	}
	const want = "# keep me\n"
	if err := os.WriteFile(ep, []byte(want), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := EnsureMemoryDir(tmp); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(ep)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("entrypoint overwritten: got %q want %q", string(got), want)
	}
}
