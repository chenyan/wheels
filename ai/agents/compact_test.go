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

func TestDefaultCompactor_TracksAllUsageFieldsRefreshesContextAndTriggersWhenRemainZero(t *testing.T) {
	prov := &scriptedProvider{
		turns: []*ai.GenOut{
			{
				Text: "summary",
				Usage: ai.Usage{
					PromptTokens:             500,
					CompletionTokens:         100,
					CacheCreationInputTokens: 80,
					CacheReadInputTokens:     300,
					ReasoningTokens:          40,
				},
			},
		},
	}
	ag := New(prov, "tester", "gpt-4o", 1024, "system prompt", nil)
	// Simulate overflowed context where ContextRemaining is clamped to 0.
	ag.applyUsage(ai.Usage{PromptTokens: ag.ModelContextSize + 1000, CompletionTokens: 10})
	if ag.ContextRemaining != 0 {
		t.Fatalf("expected ContextRemaining=0, got %d", ag.ContextRemaining)
	}

	c := NewDefaultCompactor(CompactConfig{
		Auto: AutoCompactConfig{
			Enabled:             true,
			TriggerUsageRatio:   2.0, // disable ratio trigger to verify TriggerRemainTokens works when ContextRemaining==0
			TriggerRemainTokens: 4000,
			MinHistoryMessages:  4,
			KeepRecentMessages:  2,
			CooldownTurns:       1,
		},
	})

	history := []ai.ModelMessage{
		ai.UserText("u1"),
		{Role: ai.RoleAssistant, Parts: []ai.ContentPart{ai.TextPart{Text: "a1"}}},
		ai.UserText("u2"),
		{Role: ai.RoleAssistant, Parts: []ai.ContentPart{ai.TextPart{Text: "a2"}}},
	}
	if !c.shouldAutoCompact(ag, &history) {
		t.Fatal("expected TriggerRemainTokens to trigger even when ContextRemaining is clamped to 0")
	}
	if err := c.BeforeModelCall(context.Background(), ag, &history); err != nil {
		t.Fatalf("BeforeModelCall failed: %v", err)
	}
	snap := ag.UsageSnapshot()
	if snap.TotalCacheCreationTokens != 80 || snap.TotalCacheReadTokens != 300 || snap.TotalReasoningTokens != 40 {
		t.Fatalf("expected compaction cache/reasoning tokens tracked, got %+v", snap)
	}
	if snap.ContextUsageRatio >= 0.5 {
		t.Fatalf("expected ContextUsageRatio refreshed downward after compact, got %f", snap.ContextUsageRatio)
	}

	// Verify estimateRequestTokens includes system, tools, thinking, images, and CJK weighting.
	agWithTools := New(prov, "t", "gpt-4o", 1024, strings.Repeat("a", 400), []tools.Tool{
		{Name: "read_file", Description: strings.Repeat("d", 400), InputSchema: json.RawMessage(`{"type":"object"}`)},
	})
	cjkMsg := []ai.ModelMessage{
		{
			Role: ai.RoleUser,
			Parts: []ai.ContentPart{
				ai.TextPart{Text: strings.Repeat("中", 100)},
				ai.ImagePart{URL: "https://example.com/img.png"},
			},
		},
		{
			Role: ai.RoleAssistant,
			Parts: []ai.ContentPart{
				ai.ThinkingPart{Thinking: strings.Repeat("x", 400)},
			},
		},
	}
	est := estimateRequestTokens(agWithTools, cjkMsg)
	// Expected roughly: 100 (sys) + 100 (tool desc) + 150 (100 CJK) + 1000 (image) + 100 (thinking) > 1400
	if est < 1400 {
		t.Fatalf("expected estimateRequestTokens >= 1400, got %d", est)
	}
}
