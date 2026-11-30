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
}
