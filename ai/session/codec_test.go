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
