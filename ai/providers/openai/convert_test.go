package openai

import (
	"encoding/json"
	"testing"

	"github.com/chenyan/wheels/ai"
)

func TestMessagesToOpenAI_MultiToolResultsInSingleRoleTool(t *testing.T) {
	msgs := []ai.ModelMessage{
		ai.UserText("run two tools"),
		{
			Role: ai.RoleAssistant,
			Parts: []ai.ContentPart{
				ai.ToolCallPart{ID: "call_1", Name: "t1", Arguments: json.RawMessage(`{"a":1}`)},
				ai.ToolCallPart{ID: "call_2", Name: "t2", Arguments: json.RawMessage(`{"b":2}`)},
			},
		},
		{
			Role: ai.RoleTool,
			Parts: []ai.ContentPart{
				ai.ToolResultPart{ToolCallID: "call_1", Content: "res1"},
				ai.ToolResultPart{ToolCallID: "call_2", Content: "res2"},
			},
		},
	}

	out, err := messagesToOpenAI(msgs)
	if err != nil {
		t.Fatalf("messagesToOpenAI failed: %v", err)
	}
	if len(out) != 4 {
		t.Fatalf("expected 4 openai messages (user, assistant, 2 tool), got %d", len(out))
	}
	if out[2].OfTool == nil || out[2].OfTool.ToolCallID != "call_1" {
		t.Fatalf("unexpected 3rd message: %+v", out[2])
	}
	if out[3].OfTool == nil || out[3].OfTool.ToolCallID != "call_2" {
		t.Fatalf("unexpected 4th message: %+v", out[3])
	}
}
