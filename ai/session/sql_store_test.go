//go:build sqlsession

// SQL 集成测试依赖 modernc.org/sqlite：go get modernc.org/sqlite && go test -tags=sqlsession ./ai/session/...

package session

import (
	"context"
	"database/sql"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/chenyan/wheels/ai"
)

func TestSQLStore(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	st := &SQLStore{DB: db}
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	s := New()
	s.UID = "u1"
	s.Append(ai.UserText("sql"))
	if err := st.Save(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	loaded, err := st.Load(context.Background(), s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.UID != "u1" || len(loaded.Messages()) != 1 {
		t.Fatalf("%+v %v", loaded, loaded.Messages())
	}
	meta, err := st.List(context.Background(), ListOptions{UID: "u1"})
	if err != nil || len(meta) != 1 {
		t.Fatalf("list %v %v", meta, err)
	}
	if err := st.Delete(context.Background(), s.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Load(context.Background(), s.ID); err != ErrNotFound {
		t.Fatalf("got %v", err)
	}
}

func TestSQLStore_ListOrderingWholeVsFractionalSecond(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	st := &SQLStore{DB: db}
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}

	// Whole second (earlier) vs fractional second (later).
	// Under RFC3339Nano, "...00Z" > "...00.5Z" lexicographically because 'Z' > '.'!
	older := New()
	older.UpdatedAt = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	newer := New()
	newer.UpdatedAt = time.Date(2026, 11, 30, 12, 0, 0, 500_000_000, time.UTC)

	if err := st.Save(context.Background(), older); err != nil {
		t.Fatal(err)
	}
	if err := st.Save(context.Background(), newer); err != nil {
		t.Fatal(err)
	}
	items, err := st.List(context.Background(), ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].ID != newer.ID || items[1].ID != older.ID {
		t.Fatalf("wrong descending order: got [%s, %s], want [%s, %s]", items[0].ID, items[1].ID, newer.ID, older.ID)
	}
}
