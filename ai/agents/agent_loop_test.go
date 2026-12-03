package agents

import (
	"context"
	"encoding/json"
	"io"
	"testing"

	"github.com/chenyan/wheels/ai"
	"github.com/chenyan/wheels/ai/agents/tools"
)

type fakeStreamReader struct {
	events []ai.StreamEvent
	idx    int
}

func (f *fakeStreamReader) Next(_ context.Context) (ai.StreamEvent, error) {
	if f.idx >= len(f.events) {
		return ai.StreamEvent{}, io.EOF
	}
	ev := f.events[f.idx]
	f.idx++
	return ev, nil
}

func (f *fakeStreamReader) Close() error { return nil }

type scriptedProvider struct {
	turns   []*ai.GenOut
	callIdx int
	reqs    []*ai.Gen
}

func (p *scriptedProvider) Generate(_ context.Context, req *ai.Gen) (*ai.GenOut, error) {
	p.reqs = append(p.reqs, req)
	out := p.turns[p.callIdx]
	p.callIdx++
	return out, nil
}

func (p *scriptedProvider) Stream(_ context.Context, req *ai.Gen) (ai.StreamReader, error) {
	// Snapshot messages at call time.
	cp := *req
	cp.Messages = append([]ai.ModelMessage(nil), req.Messages...)
	p.reqs = append(p.reqs, &cp)
	out := p.turns[p.callIdx]
	p.callIdx++
	return &fakeStreamReader{
		events: []ai.StreamEvent{
			{
				Kind: ai.StreamKindFinish,
				Finish: &ai.StreamFinish{
					Reason: out.FinishReason,
					Usage:  out.Usage,
					Out:    out,
				},
			},
		},
	}, nil
}

func (p *scriptedProvider) GenerateImage(_ context.Context, _ *ai.Img) (*ai.ImgOut, error) {
	return nil, ai.ErrUnsupported
}

func TestRunLoop_AppendsToolResultsWithRoleTool(t *testing.T) {
	t.Setenv("AGX_DISABLE_MEMORY", "1")

	prov := &scriptedProvider{
		turns: []*ai.GenOut{
			{
				FinishReason: ai.FinishToolCalls,
				Message: &ai.ModelMessage{
					Role: ai.RoleAssistant,
					Parts: []ai.ContentPart{
						ai.ToolCallPart{ID: "call_1", Name: "echo", Arguments: json.RawMessage(`{"v":"a"}`)},
						ai.ToolCallPart{ID: "call_2", Name: "echo", Arguments: json.RawMessage(`{"v":"b"}`)},
					},
				},
			},
			{
				Text:         "done",
				FinishReason: ai.FinishStop,
				Message: &ai.ModelMessage{
					Role:  ai.RoleAssistant,
					Parts: []ai.ContentPart{ai.TextPart{Text: "done"}},
				},
			},
		},
	}

	echoTool := tools.Tool{
		Name: "echo",
		Function: func(_ context.Context, input json.RawMessage, _ func(string)) (string, error) {
			return "out:" + string(input), nil
		},
	}

	ag := New(prov, "tester", "gpt-4o", 1024, "sys", []tools.Tool{echoTool})
	var history []ai.ModelMessage
	in := ai.UserText("go")
	res, err := ag.RunLoop(context.Background(), LoopOptions{
		Input:   &in,
		History: &history,
	})
	if err != nil {
		t.Fatalf("RunLoop failed: %v", err)
	}
	if res.Text != "done" || res.ToolCalls != 2 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if len(history) != 4 {
		t.Fatalf("expected 4 messages in history, got %d", len(history))
	}
	if history[2].Role != ai.RoleTool {
		t.Fatalf("expected tool results message role %q, got %q", ai.RoleTool, history[2].Role)
	}
	if len(history[2].Parts) != 2 {
		t.Fatalf("expected 2 ToolResultParts, got %d", len(history[2].Parts))
	}
	tr0, ok0 := history[2].Parts[0].(ai.ToolResultPart)
	tr1, ok1 := history[2].Parts[1].(ai.ToolResultPart)
	if !ok0 || !ok1 || tr0.ToolCallID != "call_1" || tr1.ToolCallID != "call_2" {
		t.Fatalf("unexpected tool result parts: %+v", history[2].Parts)
	}
}

func TestAgent_SubAgentTaskDelegation(t *testing.T) {
	t.Setenv("AGX_DISABLE_MEMORY", "1")
	subProv := &scriptedProvider{
		turns: []*ai.GenOut{
			{
				Text:         "subagent-answer",
				FinishReason: ai.FinishStop,
				Message:      &ai.ModelMessage{Role: ai.RoleAssistant, Parts: []ai.ContentPart{ai.TextPart{Text: "subagent-answer"}}},
			},
		},
	}
	sub := New(subProv, "researcher", "gpt-4o", 512, "sub sys", nil)

	mainProv := &scriptedProvider{
		turns: []*ai.GenOut{
			{
				FinishReason: ai.FinishToolCalls,
				Message: &ai.ModelMessage{
					Role: ai.RoleAssistant,
					Parts: []ai.ContentPart{
						ai.ToolCallPart{
							ID:        "t1",
							Name:      "task",
							Arguments: json.RawMessage(`{"agent_name":"researcher","description":"find facts","prompt":"check status"}`),
						},
					},
				},
			},
			{
				Text:         "final: subagent-answer",
				FinishReason: ai.FinishStop,
				Message:      &ai.ModelMessage{Role: ai.RoleAssistant, Parts: []ai.ContentPart{ai.TextPart{Text: "final: subagent-answer"}}},
			},
		},
	}
	mainAg := New(mainProv, "main", "gpt-4o", 512, "main sys", nil)
	mainAg.AddSubAgent("researcher", sub)
	mainAg.AddTool(mainAg.TaskToolDef())

	in := ai.UserText("delegate")
	res, err := mainAg.RunLoop(context.Background(), LoopOptions{Input: &in})
	if err != nil {
		t.Fatalf("RunLoop with subagent failed: %v", err)
	}
	if res.Text != "final: subagent-answer" {
		t.Fatalf("unexpected result: %q", res.Text)
	}
}

func TestAgent_AsyncMemoryExtractionAndCursor(t *testing.T) {
	t.Setenv("AGX_DISABLE_MEMORY", "")
	wd := t.TempDir()

	prov := &scriptedProvider{
		turns: []*ai.GenOut{
			{
				Text:         "ack",
				FinishReason: ai.FinishStop,
				Message:      &ai.ModelMessage{Role: ai.RoleAssistant, Parts: []ai.ContentPart{ai.TextPart{Text: "ack"}}},
			},
			{
				Text: `{"memories":[{"name":"Pref","description":"User prefers Go","type":"user","content":"User prefers Go 1.26","index":"Prefers Go"}]}`,
			},
		},
	}
	ag := New(prov, "tester", "gpt-4o", 512, "sys", nil)
	ag.AsyncMemory = true
	if err := ag.SyncMemoryFromWorkdir(wd); err != nil {
		t.Fatal(err)
	}
	in := ai.UserText("Remember I prefer Go")
	var history []ai.ModelMessage
	if _, err := ag.RunLoop(context.Background(), LoopOptions{Input: &in, History: &history}); err != nil {
		t.Fatalf("RunLoop failed: %v", err)
	}
	ag.WaitMemory()

	// Running maybeExtractSessionMemory again with unchanged history must be a no-op (cursor already caught up).
	callsBefore := prov.callIdx
	if err := ag.maybeExtractSessionMemory(context.Background(), &history); err != nil {
		t.Fatalf("second extract failed: %v", err)
	}
	if prov.callIdx != callsBefore {
		t.Fatalf("expected incremental cursor to skip unchanged history, got %d -> %d calls", callsBefore, prov.callIdx)
	}
}

func TestAgent_RegisterModelContextSizeAndUsageTracking(t *testing.T) {
	RegisterModelContextSize("custom-my-model", 512000)
	if got := inferModelContextSize("CUSTOM-MY-MODEL"); got != 512000 {
		t.Fatalf("expected 512000, got %d", got)
	}
	if got := inferModelContextSize("gpt-4.1-mini"); got != 1000000 {
		t.Fatalf("expected 1000000 for gpt-4.1, got %d", got)
	}

	ag := New(&scriptedProvider{}, "u", "claude-sonnet-4", 1024, "", nil)
	ag.applyUsage(ai.Usage{
		PromptTokens:             1000,
		CompletionTokens:         200,
		CacheCreationInputTokens: 300,
		CacheReadInputTokens:     500,
		ReasoningTokens:          80,
	})
	if ag.ContextUsage != 1000 || ag.TotalCacheCreationTokens != 300 || ag.TotalCacheReadTokens != 500 || ag.TotalReasoningTokens != 80 {
		t.Fatalf("unexpected agent usage stats: ctx=%d cc=%d cr=%d reason=%d",
			ag.ContextUsage, ag.TotalCacheCreationTokens, ag.TotalCacheReadTokens, ag.TotalReasoningTokens)
	}

	// Zero-usage response must not clobber ContextUsage.
	ag.applyUsage(ai.Usage{})
	if ag.ContextUsage != 1000 || ag.ContextUsageRatio == 0 {
		t.Fatalf("expected zero usage to preserve ContextUsage, got ctx=%d ratio=%f", ag.ContextUsage, ag.ContextUsageRatio)
	}
}

func TestInferModelContextSize_AccuracyAndWordBoundary(t *testing.T) {
	cases := map[string]int64{
		"gpt-3.5-turbo":      16385,
		"gpt-4":              8192,
		"gpt-4-32k":          32768,
		"gpt-4o-mini":        128000,
		"gpt-4-turbo":        128000,
		"gpt-4.1-mini":       1000000,
		"gemini-3-pro":       1000000,
		"o1-mini":            128000,
		"o1-preview":         128000,
		"o3-mini":            200000,
		"openai/o4-mini":     200000,
		"custom-pro1-model":  0,
		"custom-turbo4-fast": 0,
		"custom-studio3":     0,
	}
	for model, want := range cases {
		if got := inferModelContextSize(model); got != want {
			t.Errorf("inferModelContextSize(%q) = %d, want %d", model, got, want)
		}
	}
}

func TestAgent_SubAgentMemoryAndResetHistoryUsageTracking(t *testing.T) {
	t.Setenv("AGX_DISABLE_MEMORY", "")
	wd := t.TempDir()

	subProv := &scriptedProvider{
		turns: []*ai.GenOut{
			{
				Text:         "sub-ok",
				FinishReason: ai.FinishStop,
				Usage:        ai.Usage{PromptTokens: 400, CompletionTokens: 60, CacheReadInputTokens: 100},
				Message:      &ai.ModelMessage{Role: ai.RoleAssistant, Parts: []ai.ContentPart{ai.TextPart{Text: "sub-ok"}}},
			},
		},
	}
	sub := New(subProv, "helper", "claude-haiku-4", 512, "sub", nil)

	mainProv := &scriptedProvider{
		turns: []*ai.GenOut{
			{
				FinishReason: ai.FinishToolCalls,
				Usage:        ai.Usage{PromptTokens: 1000, CompletionTokens: 50, CacheCreationInputTokens: 200},
				Message: &ai.ModelMessage{
					Role: ai.RoleAssistant,
					Parts: []ai.ContentPart{
						ai.ToolCallPart{
							ID:        "t1",
							Name:      "task",
							Arguments: json.RawMessage(`{"agent_name":"helper","description":"help","prompt":"do it"}`),
						},
					},
				},
			},
			{
				Text:         "done",
				FinishReason: ai.FinishStop,
				Usage:        ai.Usage{PromptTokens: 1200, CompletionTokens: 80, CacheReadInputTokens: 700},
				Message:      &ai.ModelMessage{Role: ai.RoleAssistant, Parts: []ai.ContentPart{ai.TextPart{Text: "done"}}},
			},
			// Async memory extraction call:
			{
				Text:  `{"memories":[]}`,
				Usage: ai.Usage{PromptTokens: 300, CompletionTokens: 20, CacheReadInputTokens: 50},
			},
		},
	}

	mainAg := New(mainProv, "main", "claude-sonnet-4", 1024, "sys", nil)
	mainAg.AsyncMemory = true
	if err := mainAg.SyncMemoryFromWorkdir(wd); err != nil {
		t.Fatal(err)
	}
	mainAg.AddSubAgent("helper", sub)
	mainAg.AddTool(mainAg.TaskToolDef())

	// Concurrently read UsageSnapshot during RunLoop + async memory extraction to verify -race safety.
	stopRead := make(chan struct{})
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		for {
			select {
			case <-stopRead:
				return
			default:
				_ = mainAg.UsageSnapshot()
			}
		}
	}()

	in := ai.UserText("go")
	res, err := mainAg.RunLoop(context.Background(), LoopOptions{Input: &in})
	if err != nil {
		close(stopRead)
		<-readDone
		t.Fatalf("RunLoop failed: %v", err)
	}
	mainAg.WaitMemory()
	close(stopRead)
	<-readDone

	// LoopResult includes main turns (1000+1200 in, 50+80 out) + subagent (400 in, 60 out), excluding async memory.
	if res.Usage.PromptTokens != 2600 || res.Usage.CompletionTokens != 190 || res.Usage.CacheReadInputTokens != 800 || res.Usage.CacheCreationInputTokens != 200 {
		t.Fatalf("unexpected LoopResult.Usage: %+v", res.Usage)
	}
	if res.UsageByModel["claude-sonnet-4"].PromptTokens != 2200 || res.UsageByModel["claude-haiku-4"].PromptTokens != 400 {
		t.Fatalf("unexpected LoopResult.UsageByModel: %+v", res.UsageByModel)
	}

	// Agent snapshot includes main + subagent + async memory extraction, while ContextUsage stays on main's last turn (1200).
	snap := mainAg.UsageSnapshot()
	if snap.ContextUsage != 1200 {
		t.Fatalf("expected main ContextUsage=1200 (not overwritten by sub/memory), got %d", snap.ContextUsage)
	}
	if snap.TotalInputTokens != 2900 || snap.TotalOutputTokens != 210 || snap.TotalCacheReadTokens != 850 || snap.TotalCacheCreationTokens != 200 {
		t.Fatalf("unexpected agent UsageSnapshot totals: %+v", snap)
	}
	if snap.ByModel["claude-sonnet-4"].PromptTokens != 2500 || snap.ByModel["claude-haiku-4"].PromptTokens != 400 {
		t.Fatalf("unexpected agent ByModel: %+v", snap.ByModel)
	}

	// ResetHistory must reset ContextUsage* even before the next turn returns.
	mainProv.turns = append(mainProv.turns, &ai.GenOut{
		Text:         "fresh",
		FinishReason: ai.FinishStop,
		Usage:        ai.Usage{}, // zero usage simulates DisableStreamUsage
		Message:      &ai.ModelMessage{Role: ai.RoleAssistant, Parts: []ai.ContentPart{ai.TextPart{Text: "fresh"}}},
	})
	t.Setenv("AGX_DISABLE_MEMORY", "1")
	in2 := ai.UserText("new session")
	if _, err := mainAg.RunLoop(context.Background(), LoopOptions{ResetHistory: true, Input: &in2}); err != nil {
		t.Fatalf("second RunLoop failed: %v", err)
	}
	snap2 := mainAg.UsageSnapshot()
	if snap2.ContextUsage != 0 || snap2.ContextUsageRatio != 0 || snap2.ContextRemaining != 0 {
		t.Fatalf("expected ResetHistory to zero ContextUsage*, got %+v", snap2)
	}
}

func TestAgent_DreamUsageRollup(t *testing.T) {
	t.Setenv("AGX_DISABLE_MEMORY", "")
	wd := t.TempDir()
	prov := &scriptedProvider{
		turns: []*ai.GenOut{
			{
				Text:         "consolidated",
				FinishReason: ai.FinishStop,
				Usage:        ai.Usage{PromptTokens: 600, CompletionTokens: 90, CacheReadInputTokens: 250},
				Message:      &ai.ModelMessage{Role: ai.RoleAssistant, Parts: []ai.ContentPart{ai.TextPart{Text: "consolidated"}}},
			},
		},
	}
	ag := New(prov, "main", "claude-sonnet-4", 1024, "sys", nil)
	ag.applyUsage(ai.Usage{PromptTokens: 1000, CompletionTokens: 100})
	if _, err := ag.runDreamLLMConsolidation(context.Background(), wd, []string{"s1"}); err != nil {
		t.Fatalf("runDreamLLMConsolidation failed: %v", err)
	}
	snap := ag.UsageSnapshot()
	if snap.ContextUsage != 1000 {
		t.Fatalf("expected parent ContextUsage=1000 preserved, got %d", snap.ContextUsage)
	}
	if snap.TotalInputTokens != 1600 || snap.TotalOutputTokens != 190 || snap.TotalCacheReadTokens != 250 {
		t.Fatalf("expected dream usage rolled up into parent, got %+v", snap)
	}
}
