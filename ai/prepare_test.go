package ai

import "testing"

func TestPrepare(t *testing.T) {
	_, _, err := Prepare(&Gen{Model: "x"})
	if err == nil {
		t.Fatal("expected error for empty messages")
	}
	sys, msgs, err := Prepare(&Gen{
		Model:  "m",
		System: "sys",
		Prompt: "hello",
	})
	if err != nil {
		t.Fatal(err)
	}
	if sys != "sys" {
		t.Fatalf("system: got %q", sys)
	}
	if len(msgs) != 1 || msgs[0].Role != RoleUser {
		t.Fatalf("messages: %+v", msgs)
	}
}
