package agents

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/chenyan/wheels/ai"
	"github.com/chenyan/wheels/ai/agents/memory"
	"github.com/chenyan/wheels/ai/agents/tools"
)

func TestDefaultCompactor_SafePivotDoesNotOrphanToolResult(t *testing.T) {
	prov := &scriptedProvider{
		turns: []*ai.GenOut{
			{Text: "summary of early turns", Usage: ai.Usage{PromptTokens: 50, CompletionTokens: 10}},
		},
	}
	ag := New(prov, "tester", "gpt-4o", 1024, "sys", nil)
	ag.ContextUsageRatio = 0.9

	// History where desired pivot (len=6, keep=3 -> desired=3) lands directly on RoleTool!
	history := []ai.ModelMessage{
		ai.UserText("turn 1"),
		{Role: ai.RoleAssistant, Parts: []ai.ContentPart{ai.TextPart{Text: "resp 1"}}},
		{Role: ai.RoleAssistant, Parts: []ai.ContentPart{ai.ToolCallPart{ID: "c1", Name: "echo", Arguments: json.RawMessage(`{}`)}}},
		{Role: ai.RoleTool, Parts: []ai.ContentPart{ai.ToolResultPart{ToolCallID: "c1", Content: "ok"}}},
		{Role: ai.RoleAssistant, Parts: []ai.ContentPart{ai.TextPart{Text: "resp 2"}}},
		ai.UserText("turn 2"),
	}

	c := NewDefaultCompactor(CompactConfig{
		Auto: AutoCompactConfig{
			Enabled:            true,
			TriggerUsageRatio:  0.7,
			MinHistoryMessages: 4,
			KeepRecentMessages: 3,
			CooldownTurns:      1,
		},
	})
	if err := c.BeforeModelCall(context.Background(), ag, &history); err != nil {
		t.Fatalf("BeforeModelCall failed: %v", err)
	}

	// Verify no orphaned RoleTool at start of remaining slice after summary.
	for i, m := range history {
		if m.Role == ai.RoleTool {
			if i == 0 || !hasToolCallPart(history[i-1]) {
				t.Fatalf("orphaned RoleTool at index %d: %+v", i, history)
			}
		}
	}
	if ag.TotalInputTokens != 50 || ag.TotalOutputTokens != 10 {
		t.Fatalf("expected compaction tokens tracked (50/10), got %d/%d", ag.TotalInputTokens, ag.TotalOutputTokens)
	}
}

func TestDefaultCompactor_InsertsBridgeBeforeUserMessage(t *testing.T) {
	prov := &scriptedProvider{
		turns: []*ai.GenOut{{Text: "compact summary"}},
	}
	ag := New(prov, "tester", "gpt-4o", 1024, "sys", nil)
	ag.ContextUsageRatio = 0.9

	history := []ai.ModelMessage{
		ai.UserText("u1"),
		{Role: ai.RoleAssistant, Parts: []ai.ContentPart{ai.TextPart{Text: "a1"}}},
		ai.UserText("u2"),
		{Role: ai.RoleAssistant, Parts: []ai.ContentPart{ai.TextPart{Text: "a2"}}},
	}

	c := NewDefaultCompactor(CompactConfig{
		Auto: AutoCompactConfig{
			Enabled:            true,
			TriggerUsageRatio:  0.7,
			MinHistoryMessages: 4,
			KeepRecentMessages: 2,
			CooldownTurns:      1,
		},
	})
	if err := c.BeforeModelCall(context.Background(), ag, &history); err != nil {
		t.Fatalf("BeforeModelCall failed: %v", err)
	}
	if len(history) != 4 {
		t.Fatalf("expected summary + bridge + u2 + a2 (4 msgs), got %d", len(history))
	}
	if history[0].Role != ai.RoleUser || history[1].Role != ai.RoleAssistant || history[2].Role != ai.RoleUser {
		t.Fatalf("expected alternating user/assistant/user, got %q/%q/%q", history[0].Role, history[1].Role, history[2].Role)
	}
}

func TestDefaultCompactor_MicroCompactUTF8Safe(t *testing.T) {
	c := NewDefaultCompactor(CompactConfig{
		Micro: MicroCompactConfig{
			Enabled:        true,
			ThresholdChars: 10,
			KeepHeadChars:  4,
			KeepTailChars:  4,
		},
	})
	tr := c.CompactToolResult(nil, ai.ToolResultPart{
		ToolCallID: "c1",
		Content:    "中文字符一二三四五六七八九十十一十二",
	})
	if !utf8.ValidString(tr.Content) {
		t.Fatalf("micro-compact produced invalid UTF-8: %q", tr.Content)
	}
	if !strings.Contains(tr.Content, "中文字符") || !strings.Contains(tr.Content, "十一十二") {
		t.Fatalf("unexpected micro-compact head/tail: %q", tr.Content)
	}
}

func TestRunLoop_MaxToolCallsDoesNotOrphanToolCallsAndTruncatesUTF8(t *testing.T) {
	t.Setenv("AGX_DISABLE_MEMORY", "1")
	prov := &scriptedProvider{
		turns: []*ai.GenOut{
			{
				FinishReason: ai.FinishToolCalls,
				Message: &ai.ModelMessage{
					Role: ai.RoleAssistant,
					Parts: []ai.ContentPart{
						ai.ToolCallPart{ID: "call_1", Name: "zh", Arguments: json.RawMessage(`{}`)},
						ai.ToolCallPart{ID: "call_2", Name: "zh", Arguments: json.RawMessage(`{}`)},
					},
				},
			},
		},
	}
	zhTool := tools.Tool{
		Name: "zh",
		Function: func(_ context.Context, _ json.RawMessage, _ func(string)) (string, error) {
			return "中文测试输出一二三四五", nil
		},
	}
	ag := New(prov, "tester", "gpt-4o", 1024, "sys", []tools.Tool{zhTool})
	var history []ai.ModelMessage
	in := ai.UserText("go")
	res, err := ag.RunLoop(context.Background(), LoopOptions{
		Input:              &in,
		History:            &history,
		MaxToolCalls:       1,
		MaxToolResultChars: 4,
	})
	if err != nil {
		t.Fatalf("RunLoop failed: %v", err)
	}
	if !res.HitToolLimit {
		t.Fatal("expected HitToolLimit=true")
	}
	if len(history) != 3 || history[2].Role != ai.RoleTool || len(history[2].Parts) != 2 {
		t.Fatalf("expected RoleTool with 2 paired ToolResultParts, got %+v", history)
	}
	tr0 := history[2].Parts[0].(ai.ToolResultPart)
	tr1 := history[2].Parts[1].(ai.ToolResultPart)
	if !utf8.ValidString(tr0.Content) || tr0.Content != "中文测试" {
		t.Fatalf("expected UTF-8 safe truncation '中文测试', got %q", tr0.Content)
	}
	if tr1.ToolCallID != "call_2" || !tr1.IsError {
		t.Fatalf("expected synthetic error tool_result for call_2, got %+v", tr1)
	}
}

func TestSyncMemory_CombinedSetsMemoryWorkdirAndYAMLSpecialChars(t *testing.T) {
	t.Setenv("AGX_DISABLE_MEMORY", "")
	wd := t.TempDir()
	ag := New(&scriptedProvider{}, "tester", "gpt-4o", 1024, "sys", nil)
	if err := ag.SyncMemoryFromWorkdirWithConfig(wd, memory.SyncConfig{
		Mode:   memory.InjectCombined,
		Prompt: memory.DefaultPromptOptions(),
	}); err != nil {
		t.Fatalf("SyncMemoryFromWorkdirWithConfig failed: %v", err)
	}
	if ag.memoryWorkdir != wd {
		t.Fatalf("expected memoryWorkdir=%q in InjectCombined mode, got %q", wd, ag.memoryWorkdir)
	}

	// Verify persistExtractedMemories safely escapes YAML special characters.
	err := persistExtractedMemories(wd, []extractedMemory{
		{
			Name:        "Rule: use #1 \"strict\" YAML",
			Description: "Key: value # comment",
			Type:        "feedback",
			Content:     "Always validate YAML.",
			Index:       "Rule: use strict YAML",
		},
	})
	if err != nil {
		t.Fatalf("persistExtractedMemories failed: %v", err)
	}
	headers, err := memory.ScanMemoryFilesForWorkdir(wd)
	if err != nil {
		t.Fatalf("ScanMemoryFilesForWorkdir failed: %v", err)
	}
	if len(headers) != 1 || headers[0].Description != "Key: value # comment" || headers[0].Type != memory.TypeFeedback {
		raw, _ := os.ReadFile(filepath.Join(wd, ".agx", "memory", headers[0].Filename))
		t.Fatalf("failed to parse marshaled YAML frontmatter: headers=%+v raw=%s", headers, string(raw))
	}
}
