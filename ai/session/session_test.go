package session

import (
	"testing"

	"github.com/chenyan/wheels/ai"
)

func TestNew_Clear_Fork(t *testing.T) {
	s := New()
	if s.ID == "" {
		t.Fatal("empty id")
	}
	s.UID = "u1"
	s.Title = "t"
	s.Append(ai.UserText("a"))
	id1 := s.ID
	s.Clear()
	if s.ID == id1 {
		t.Fatal("Clear should new id")
	}
	if len(s.Messages()) != 0 {
		t.Fatal("messages not empty")
	}
	s2 := New()
	s2.UID = "u2"
	s2.Append(ai.UserText("x"))
	f := s2.Fork()
	if f.ID == s2.ID {
		t.Fatal("fork new id")
	}
	if f.UID != "u2" {
		t.Fatalf("uid %q", f.UID)
	}
	if len(f.Messages()) != 1 {
		t.Fatal("fork copy messages")
	}
}

func TestSessionJSON_roundtrip(t *testing.T) {
	s := New()
	s.UID = "user-1"
	s.AgentName = "main"
	s.Append(ai.UserText("ping"))
	data, err := s.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	out, err := UnmarshalSession(data)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != s.ID || out.UID != s.UID {
		t.Fatalf("meta %+v vs %+v", out.ID, s.ID)
	}
	if len(out.Messages()) != 1 {
		t.Fatal(out.Messages())
	}
}
