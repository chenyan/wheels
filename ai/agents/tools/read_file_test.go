package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestResolveReadLineRange_pathOnlyDefaults(t *testing.T) {
	from, to := resolveReadLineRange(ReadFileInput{})
	if from != 1 || to != ReadMaxLines {
		t.Fatalf("empty input: got L%d-%d, want L1-%d", from, to, ReadMaxLines)
	}
}

func TestResolveReadLineRange_offsetLimit(t *testing.T) {
	from, to := resolveReadLineRange(ReadFileInput{Offset: 200, Limit: 50})
	if from != 201 || to != 250 {
		t.Fatalf("offset 200 limit 50: got L%d-%d, want L201-250", from, to)
	}
}

func TestResolveReadLineRange_limitCapped(t *testing.T) {
	from, to := resolveReadLineRange(ReadFileInput{Offset: 0, Limit: 99999})
	if got := to - from + 1; got != ReadMaxLines {
		t.Fatalf("span got %d, want %d", got, ReadMaxLines)
	}
}

func TestReadFile_onlyPath(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(p, []byte("a\nb\nc\n"), 0644); err != nil {
		t.Fatal(err)
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	old := Workdir
	Workdir = "."
	t.Cleanup(func() {
		Workdir = old
		_ = os.Chdir(wd)
	})

	out, err := ReadFile(context.Background(), json.RawMessage(`{"path":"f.txt"}`), func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if out != "a\nb\nc" {
		t.Fatalf("content %q", out)
	}
}

func TestReadFile_offsetZeroLimitZero(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(p, []byte("x\n"), 0644); err != nil {
		t.Fatal(err)
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	old := Workdir
	Workdir = "."
	t.Cleanup(func() {
		Workdir = old
		_ = os.Chdir(wd)
	})

	out, err := ReadFile(context.Background(), json.RawMessage(`{"path":"f.txt","offset":0,"limit":0}`), func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if out != "x" {
		t.Fatalf("offset=0 limit=0 should use defaults, got %q", out)
	}
}
