package agents

import (
	"testing"
)

func TestStripHitlMarkers(t *testing.T) {
	s := "Hello\n<hitl>{\"type\":\"text\",\"question\":\"x\"}</hitl>\nTail"
	got := StripHitlMarkers(s)
	want := "Hello\n\nTail"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestExtractHitlPayload(t *testing.T) {
	raw, ok := ExtractHitlPayload(`prefix <hitl>{"type":"confirm","question":"ok?"}</hitl>`)
	if !ok {
		t.Fatal("expected ok")
	}
	if string(raw) != `{"type":"confirm","question":"ok?"}` {
		t.Fatalf("raw: %s", raw)
	}
}

func TestTryHitlMarker(t *testing.T) {
	in, ok := TryHitlMarker(`See <hitl>{"type":"text","question":"Name?"}</hitl>`)
	if !ok {
		t.Fatal("expected ok")
	}
	if in.Type != "text" || in.Question != "Name?" {
		t.Fatalf("%+v", in)
	}
}
