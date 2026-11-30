package session

import (
	"encoding/json"
	"testing"

	"github.com/chenyan/wheels/ai"
)

func TestMarshalMessages_roundtrip(t *testing.T) {
	msgs := []ai.ModelMessage{
		ai.UserText("hello"),
		{
			Role: ai.RoleAssistant,
			Parts: []ai.ContentPart{
				ai.TextPart{Text: "hi"},
				ai.ToolCallPart{ID: "c1", Name: "bash", Arguments: json.RawMessage(`{"cmd":"ls"}`)},
			},
		},
		{
			Role: ai.RoleTool,
			Name: "bash",
			Parts: []ai.ContentPart{
				ai.ToolResultPart{ToolCallID: "c1", Content: "out", IsError: false},
			},
		},
	}
	data, err := MarshalMessages(msgs)
	if err != nil {
		t.Fatal(err)
	}
	got, err := UnmarshalMessages(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(msgs) {
		t.Fatalf("len %d vs %d", len(got), len(msgs))
	}
	if got[1].Parts[1].(ai.ToolCallPart).Name != "bash" {
		t.Fatalf("tool name: %+v", got[1].Parts[1])
	}
}

func TestUnmarshalMessages_EmptyToolArgsDefaultsToEmptyObject(t *testing.T) {
	raw := []byte(`[{"role":"assistant","parts":[{"type":"tool_call","id":"c1","tool_name":"ping"}]}]`)
	msgs, err := UnmarshalMessages(raw)
	if err != nil {
		t.Fatalf("UnmarshalMessages failed: %v", err)
	}
	tc := msgs[0].Parts[0].(ai.ToolCallPart)
	if string(tc.Arguments) != "{}" {
		t.Fatalf("expected empty args defaulted to {}, got %q", string(tc.Arguments))
	}
}

func TestMarshalMessages_ThinkingPartAndCacheControlRoundtrip(t *testing.T) {
	msgs := []ai.ModelMessage{
		{
			Role:         ai.RoleUser,
			CacheControl: "ephemeral",
			Parts:        []ai.ContentPart{ai.TextPart{Text: "hi"}},
		},
		{
			Role: ai.RoleAssistant,
			Parts: []ai.ContentPart{
				ai.ThinkingPart{Thinking: "deep thought", Signature: "sig_123"},
				ai.ThinkingPart{Signature: "opaque_data", Redacted: true},
				ai.TextPart{Text: "answer"},
			},
		},
	}
	raw, err := MarshalMessages(msgs)
	if err != nil {
		t.Fatal(err)
	}
	got, err := UnmarshalMessages(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got[0].CacheControl != "ephemeral" {
		t.Fatalf("lost CacheControl: %+v", got[0])
	}
	tp0 := got[1].Parts[0].(ai.ThinkingPart)
	tp1 := got[1].Parts[1].(ai.ThinkingPart)
	if tp0.Thinking != "deep thought" || tp0.Signature != "sig_123" || tp0.Redacted {
		t.Fatalf("unexpected thinking part 0: %+v", tp0)
	}
	if !tp1.Redacted || tp1.Signature != "opaque_data" {
		t.Fatalf("unexpected thinking part 1: %+v", tp1)
	}
}
