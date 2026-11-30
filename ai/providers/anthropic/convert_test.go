package anthropic

import (
	"encoding/json"
	"testing"

	"github.com/chenyan/wheels/ai"
)

func TestMessagesToAnthropic_MultiToolResultsInSingleRoleTool(t *testing.T) {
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
				ai.ToolResultPart{ToolCallID: "call_1", Content: "res1", IsError: false},
				ai.ToolResultPart{ToolCallID: "call_2", Content: "err2", IsError: true},
			},
		},
	}

	out, err := messagesToAnthropic(msgs)
	if err != nil {
		t.Fatalf("messagesToAnthropic failed: %v", err)
	}
	if len(out) != 3 {
		t.Fatalf("expected 3 anthropic messages, got %d", len(out))
	}
	toolMsg := out[2]
	if len(toolMsg.Content) != 2 {
		t.Fatalf("expected 2 tool_result blocks, got %d", len(toolMsg.Content))
	}
	b0 := toolMsg.Content[0].OfToolResult
	b1 := toolMsg.Content[1].OfToolResult
	if b0 == nil || b1 == nil {
		t.Fatalf("expected both blocks to be OfToolResult, got %+v, %+v", toolMsg.Content[0], toolMsg.Content[1])
	}
	if b0.ToolUseID != "call_1" || b1.ToolUseID != "call_2" {
		t.Fatalf("unexpected tool use ids: %q, %q", b0.ToolUseID, b1.ToolUseID)
	}
	if b0.IsError.Value || !b1.IsError.Value {
		t.Fatalf("unexpected is_error flags: %v, %v", b0.IsError.Value, b1.IsError.Value)
	}
}

func TestMessagesToAnthropic_ConsecutiveRoleToolMerged(t *testing.T) {
	msgs := []ai.ModelMessage{
		{Role: ai.RoleTool, Parts: []ai.ContentPart{ai.ToolResultPart{ToolCallID: "c1", Content: "r1"}}},
		{Role: ai.RoleTool, Parts: []ai.ContentPart{ai.ToolResultPart{ToolCallID: "c2", Content: "r2"}}},
	}
	out, err := messagesToAnthropic(msgs)
	if err != nil {
		t.Fatalf("messagesToAnthropic failed: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("expected consecutive RoleTool to merge into 1 message, got %d", len(out))
	}
	if len(out[0].Content) != 2 {
		t.Fatalf("expected 2 blocks, got %d", len(out[0].Content))
	}
}

func TestMessagesToAnthropic_EmptyRoleToolError(t *testing.T) {
	msgs := []ai.ModelMessage{
		{Role: ai.RoleTool, Parts: []ai.ContentPart{ai.TextPart{Text: "not a tool result"}}},
	}
	if _, err := messagesToAnthropic(msgs); err == nil {
		t.Fatal("expected error for RoleTool with no ToolResultPart")
	}
}

func TestMessagesToAnthropic_MergesConsecutiveSameRole(t *testing.T) {
	msgs := []ai.ModelMessage{
		ai.UserText("memory index"),
		ai.UserText("actual user prompt"),
		{Role: ai.RoleAssistant, Parts: []ai.ContentPart{ai.TextPart{Text: "part1"}}},
		{Role: ai.RoleAssistant, Parts: []ai.ContentPart{ai.TextPart{Text: "part2"}}},
		{Role: ai.RoleTool, Parts: []ai.ContentPart{ai.ToolResultPart{ToolCallID: "c1", Content: "ok"}}},
		ai.UserText("follow-up"),
	}
	out, err := messagesToAnthropic(msgs)
	if err != nil {
		t.Fatalf("messagesToAnthropic failed: %v", err)
	}
	if len(out) != 3 {
		t.Fatalf("expected 3 merged messages (user, assistant, user), got %d", len(out))
	}
	if len(out[0].Content) != 2 || len(out[1].Content) != 2 || len(out[2].Content) != 2 {
		t.Fatalf("unexpected merged block counts: %d, %d, %d", len(out[0].Content), len(out[1].Content), len(out[2].Content))
	}
}

func TestUserPartsToBlocks_Base64ImageDataURL(t *testing.T) {
	blocks, err := userPartsToBlocks([]ai.ContentPart{
		ai.ImagePart{URL: "data:image/png;base64,iVBORw0KGgo="},
	})
	if err != nil {
		t.Fatalf("userPartsToBlocks failed: %v", err)
	}
	if len(blocks) != 1 || blocks[0].OfImage == nil || blocks[0].OfImage.Source.OfBase64 == nil {
		t.Fatalf("expected OfBase64 image block, got %+v", blocks)
	}
	src := blocks[0].OfImage.Source.OfBase64
	if string(src.MediaType) != "image/png" || src.Data != "iVBORw0KGgo=" {
		t.Fatalf("unexpected base64 source: %+v", src)
	}
}

func TestAnthropic_ThinkingAndCacheControlAndUsageNormalization(t *testing.T) {
	budget := int64(2048)
	req := &ai.Gen{
		Model:          "claude-sonnet-4-20250514",
		System:         "system prompt",
		CacheSystem:    true,
		CacheTools:     true,
		ThinkingBudget: &budget,
		Tools:          []ai.ToolDef{{Name: "bash", Description: "run", Parameters: json.RawMessage(`{"type":"object"}`)}},
		Messages: []ai.ModelMessage{
			{Role: ai.RoleUser, CacheControl: "ephemeral", Parts: []ai.ContentPart{ai.TextPart{Text: "hi"}}},
			{Role: ai.RoleAssistant, Parts: []ai.ContentPart{
				ai.ThinkingPart{Thinking: "step 1", Signature: "sig_abc"},
				ai.ThinkingPart{Signature: "redacted_blob", Redacted: true},
				ai.TextPart{Text: "hello"},
			}},
		},
	}
	sys, msgs, err := ai.Prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	params, err := buildParams(req, sys, msgs, 4096)
	if err != nil {
		t.Fatalf("buildParams failed: %v", err)
	}
	if len(params.System) != 1 || params.System[0].CacheControl.Type != "ephemeral" {
		t.Fatalf("expected ephemeral cache_control on system block: %+v", params.System)
	}
	if len(params.Tools) != 1 || params.Tools[0].OfTool.CacheControl.Type != "ephemeral" {
		t.Fatalf("expected ephemeral cache_control on last tool: %+v", params.Tools)
	}
	if params.Thinking.OfEnabled == nil || params.Thinking.OfEnabled.BudgetTokens != 2048 {
		t.Fatalf("expected thinking budget 2048: %+v", params.Thinking)
	}
	if len(params.Messages) != 2 || len(params.Messages[1].Content) != 3 {
		t.Fatalf("expected 3 assistant blocks (thinking, redacted, text), got %+v", params.Messages)
	}
	if params.Messages[1].Content[0].OfThinking == nil || params.Messages[1].Content[1].OfRedactedThinking == nil {
		t.Fatalf("unexpected thinking blocks: %+v", params.Messages[1].Content)
	}
}
