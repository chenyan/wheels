package prompts

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadString_IncludeWithVariables(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	dirA := filepath.Join(tmpDir, "dirA")
	dirB := "dirB"
	err := os.MkdirAll(filepath.Join(dirA, dirB), 0o755)
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}

	contentPath := filepath.Join(dirA, dirB, "c")
	err = os.WriteFile(contentPath, []byte("INCLUDED_CONTENT"), 0o644)
	if err != nil {
		t.Fatalf("failed to write include file: %v", err)
	}

	got := LoadString(`before {{include a b "c"}} after`, map[string]any{
		"a": dirA,
		"b": dirB,
	})

	want := "before INCLUDED_CONTENT after"
	if got != want {
		t.Fatalf("unexpected output, want %q got %q", want, got)
	}
}

func TestRenderString_ReturnsErrorWithoutPanicAndEnforcesIncludeRoot(t *testing.T) {
	t.Parallel()

	if _, err := RenderString("{{invalid", nil); err == nil {
		t.Fatal("expected syntax error from RenderString")
	}

	parent := t.TempDir()
	root := filepath.Join(parent, "prompts")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "secret.txt"), []byte("SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "ok.txt"), []byte("OK"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := RenderStringWithOptions(`{{include "ok.txt"}}`, nil, RenderOptions{IncludeRoot: root})
	if err != nil || got != "OK" {
		t.Fatalf("expected OK, got %q err=%v", got, err)
	}
	if _, err := RenderStringWithOptions(`{{include "../secret.txt"}}`, nil, RenderOptions{IncludeRoot: root}); err == nil {
		t.Fatal("expected IncludeRoot to block ../secret.txt traversal")
	}
}

func TestParseDoc_CRLFAndStrictDelimiters(t *testing.T) {
	t.Parallel()

	type meta struct {
		Name string `yaml:"name"`
		Note string `yaml:"note"`
	}
	doc := "---\r\nname: demo\r\nnote: \"---not-a-delimiter\"\r\n---\r\n\r\nBody line\r\n"
	m, body, err := ParseDoc(doc, MetaYAMLParser[meta])
	if err != nil {
		t.Fatalf("ParseDoc CRLF failed: %v", err)
	}
	if m.Name != "demo" || m.Note != "---not-a-delimiter" || body != "Body line" {
		t.Fatalf("unexpected parsed result: meta=%+v body=%q", m, body)
	}

	if _, _, err := ParseDoc("---invalid\nname: x\n---\nbody", MetaYAMLParser[meta]); err == nil {
		t.Fatal("expected error when opening line is not exact ---")
	}
}
