package session

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/chenyan/wheels/ai"
)

func TestFileStore(t *testing.T) {
	dir := t.TempDir()
	fs := &FileStore{Dir: dir}
	s := New()
	s.Append(ai.UserText("file"))
	if err := fs.Save(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	loaded, err := fs.Load(context.Background(), s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Messages()) != 1 {
		t.Fatal(loaded.Messages())
	}
	meta, err := fs.List(context.Background(), ListOptions{})
	if err != nil || len(meta) != 1 {
		t.Fatalf("list %v %v", meta, err)
	}
	if err := fs.Delete(context.Background(), s.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := fs.Load(context.Background(), s.ID); err != ErrNotFound {
		t.Fatalf("got %v", err)
	}
}

func TestFileStore_idMismatch(t *testing.T) {
	dir := t.TempDir()
	s := New()
	s.Append(ai.UserText("x"))
	meta := fileEnvelope{
		SchemaVersion: CurrentSchemaVersion,
		ID:            s.ID,
		CreatedAt:     s.CreatedAt,
		UpdatedAt:     s.UpdatedAt,
	}
	metaLine, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	msgWire, err := toWire(s.Messages()[0])
	if err != nil {
		t.Fatal(err)
	}
	msgLine, err := json.Marshal(msgWire)
	if err != nil {
		t.Fatal(err)
	}
	// wrong filename
	path := filepath.Join(dir, "wrong-id.jsonl")
	body := append(append(metaLine, '\n'), append(msgLine, '\n')...)
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
	fs := &FileStore{Dir: dir}
	_, err = fs.Load(context.Background(), "wrong-id")
	if !errors.Is(err, ErrCorruptData) {
		t.Fatalf("expected corrupt id mismatch, got %v", err)
	}
}

func TestFileStore_saveAppendsMessages(t *testing.T) {
	dir := t.TempDir()
	fs := &FileStore{Dir: dir}
	s := New()
	s.Append(ai.UserText("one"))
	if err := fs.Save(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	s.Append(ai.ModelMessage{Role: ai.RoleAssistant, Parts: []ai.ContentPart{ai.TextPart{Text: "two"}}})
	if err := fs.Save(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, s.ID+".jsonl")
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	lines := 0
	for sc.Scan() {
		lines++
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	// 1 行 meta + 2 行消息
	if lines != 3 {
		t.Fatalf("expected 3 lines, got %d", lines)
	}
}
