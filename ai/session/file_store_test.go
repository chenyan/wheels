package session

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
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
	path := filepath.Join(dir, s.CreatedAt.UTC().Format("20060102-15-04")+"_"+s.ID+".jsonl")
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

func TestFileStore_rejectsInvalidIDs(t *testing.T) {
	dir := t.TempDir()
	fs := &FileStore{Dir: dir}
	badIDs := []string{
		"",
		"../escape",
		"sub/dir",
		"foo*bar",
		"foo?bar",
		"a[0]",
		"with space",
	}
	for _, id := range badIDs {
		s := New()
		s.ID = id
		if err := fs.Save(context.Background(), s); !errors.Is(err, ErrInvalidSession) {
			t.Errorf("Save(%q): expected ErrInvalidSession, got %v", id, err)
		}
		if _, err := fs.Load(context.Background(), id); !errors.Is(err, ErrInvalidSession) {
			t.Errorf("Load(%q): expected ErrInvalidSession, got %v", id, err)
		}
		if err := fs.Delete(context.Background(), id); !errors.Is(err, ErrInvalidSession) {
			t.Errorf("Delete(%q): expected ErrInvalidSession, got %v", id, err)
		}
	}
}

func TestFileStore_persistsMetadataUpdates(t *testing.T) {
	dir := t.TempDir()
	fs := &FileStore{Dir: dir}
	s := New()
	s.Title = "initial"
	s.Append(ai.UserText("hello"))
	if err := fs.Save(context.Background(), s); err != nil {
		t.Fatal(err)
	}

	// Update metadata without adding messages.
	s.Title = "renamed"
	s.UID = "u42"
	s.AgentName = "coder"
	s.Workdir = "/tmp/ws"
	if err := fs.Save(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	loaded, err := fs.Load(context.Background(), s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Title != "renamed" || loaded.UID != "u42" || loaded.AgentName != "coder" || loaded.Workdir != "/tmp/ws" {
		t.Fatalf("metadata not persisted: %+v", loaded)
	}
}

func TestFileStore_rewritesAfterCompactionAndGrowth(t *testing.T) {
	dir := t.TempDir()
	fs := &FileStore{Dir: dir}
	s := New()
	s.Append(ai.UserText("m1"), ai.UserText("m2"))
	if err := fs.Save(context.Background(), s); err != nil {
		t.Fatal(err)
	}

	// Simulate compaction replacing history and then growing to >= original length before Save.
	s.SetMessages([]ai.ModelMessage{
		ai.UserText("<auto-compact>summary</auto-compact>"),
		ai.UserText("m3"),
		ai.UserText("m4"),
	})
	if err := fs.Save(context.Background(), s); err != nil {
		t.Fatal(err)
	}

	loaded, err := fs.Load(context.Background(), s.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := loaded.Messages()
	if len(got) != 3 {
		t.Fatalf("expected 3 messages after rewrite, got %d", len(got))
	}
	if got[0].Parts[0].(ai.TextPart).Text != "<auto-compact>summary</auto-compact>" ||
		got[1].Parts[0].(ai.TextPart).Text != "m3" ||
		got[2].Parts[0].(ai.TextPart).Text != "m4" {
		t.Fatalf("unexpected messages after compaction rewrite: %+v", got)
	}
}

func TestFileStore_largeMessageOver4MBAndMode0600AndListDedupe(t *testing.T) {
	dir := t.TempDir()
	fs := &FileStore{Dir: dir}
	s := New()
	bigText := strings.Repeat("A", 5*1024*1024) // 5MiB > old 4MiB Scanner cap
	s.Append(ai.UserText(bigText))
	if err := fs.Save(context.Background(), s); err != nil {
		t.Fatal(err)
	}

	// Verify file permissions are 0o600.
	p, err := fs.resolveExistingJSONL(s.ID)
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("expected file perm 0600, got %o", fi.Mode().Perm())
	}

	// Verify 5MiB message loads back cleanly.
	loaded, err := fs.Load(context.Background(), s.ID)
	if err != nil {
		t.Fatalf("Load 5MiB message failed: %v", err)
	}
	if len(loaded.Messages()[0].Parts[0].(ai.TextPart).Text) != len(bigText) {
		t.Fatal("loaded big message length mismatch")
	}

	// Write a legacy .json with same ID and ensure List deduplicates.
	legacyBytes, err := s.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, s.ID+".json"), legacyBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	list, err := fs.List(context.Background(), ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("expected deduplicated 1 item, got %d", len(list))
	}
}
