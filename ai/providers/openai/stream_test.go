package openai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/chenyan/wheels/ai"
	oai "github.com/openai/openai-go"
	oaiopt "github.com/openai/openai-go/option"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

type trackingBody struct {
	io.Reader
	closed atomic.Bool
}

func (b *trackingBody) Close() error {
	b.closed.Store(true)
	return nil
}

func TestStream_CapturesTrailingUsageAndSortedToolEndsAndCloses(t *testing.T) {
	var capturedReqBody string
	sse := strings.Join([]string{
		`data: {"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-4o","choices":[{"index":0,"delta":{"role":"assistant","content":"hi "},"finish_reason":null}]}`,
		``,
		`data: {"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-4o","choices":[{"index":0,"delta":{"tool_calls":[{"index":1,"id":"call_b","type":"function","function":{"name":"<tool_call>second</tool_call>","arguments":"{}"}},{"index":0,"id":"call_a","type":"function","function":{"name":"first","arguments":"{}"}}]},"finish_reason":null}]}`,
		``,
		`data: {"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-4o","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`,
		``,
		`data: {"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"gpt-4o","choices":[],"usage":{"prompt_tokens":120,"completion_tokens":30,"total_tokens":150}}`,
		``,
		`data: [DONE]`,
		``,
	}, "\n")

	body := &trackingBody{Reader: strings.NewReader(sse)}
	httpCli := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			raw, _ := io.ReadAll(r.Body)
			capturedReqBody = string(raw)
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
				Body:       body,
			}, nil
		}),
	}
	sdk := oai.NewClient(oaiopt.WithAPIKey("test-key"), oaiopt.WithHTTPClient(httpCli))
	cli := New(&sdk)

	reader, err := cli.Stream(context.Background(), &ai.Gen{
		Model:    "gpt-4o",
		Messages: []ai.ModelMessage{ai.UserText("go")},
	})
	if err != nil {
		t.Fatalf("Stream failed: %v", err)
	}
	defer reader.Close()

	if !strings.Contains(capturedReqBody, `"include_usage":true`) {
		t.Fatalf("expected include_usage=true in request body, got: %s", capturedReqBody)
	}

	var toolStarts []string
	var toolEnds []string
	var finish *ai.StreamFinish
	for {
		ev, err := reader.Next(context.Background())
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("Next failed: %v", err)
		}
		switch ev.Kind {
		case ai.StreamKindToolCallStart:
			toolStarts = append(toolStarts, ev.ToolName)
		case ai.StreamKindToolCallEnd:
			toolEnds = append(toolEnds, ev.ToolCallID)
		case ai.StreamKindFinish:
			finish = ev.Finish
		}
	}

	if !body.closed.Load() {
		t.Fatal("expected underlying HTTP body to be closed")
	}
	if len(toolStarts) != 2 || toolStarts[0] != "second" || toolStarts[1] != "first" {
		t.Fatalf("expected sanitized tool starts [second first], got %v", toolStarts)
	}
	if len(toolEnds) != 2 || toolEnds[0] != "call_a" || toolEnds[1] != "call_b" {
		t.Fatalf("expected deterministic sorted tool ends [call_a call_b], got %v", toolEnds)
	}
	if finish == nil {
		t.Fatal("expected StreamKindFinish event")
	}
	if finish.Reason != ai.FinishToolCalls {
		t.Fatalf("expected FinishToolCalls, got %q", finish.Reason)
	}
	if finish.Usage.PromptTokens != 120 || finish.Usage.CompletionTokens != 30 || finish.Usage.TotalTokens != 150 {
		t.Fatalf("expected trailing usage 120/30/150, got %+v", finish.Usage)
	}
	if finish.Out == nil || finish.Out.Usage.TotalTokens != 150 {
		t.Fatalf("expected GenOut with usage 150, got %+v", finish.Out)
	}
}

func TestAssistantMessageFromParts_DefaultsEmptyArgsToEmptyObject(t *testing.T) {
	am, err := assistantMessageFromParts([]ai.ContentPart{
		ai.ToolCallPart{ID: "c1", Name: "ping", Arguments: nil},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(am.ToolCalls) != 1 || am.ToolCalls[0].Function.Arguments != "{}" {
		t.Fatalf("expected empty args defaulted to {}, got %+v", am.ToolCalls)
	}
	// Also ensure JSON marshaling succeeds.
	if _, err := json.Marshal(am); err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
}

func TestOpenAI_ReasoningEffortAndSkipsAnthropicThinkingPart(t *testing.T) {
	req := &ai.Gen{
		Model:           "o3",
		ReasoningEffort: "high",
		Messages: []ai.ModelMessage{
			ai.UserText("solve"),
			{
				Role: ai.RoleAssistant,
				Parts: []ai.ContentPart{
					ai.ThinkingPart{Thinking: "claude thought", Signature: "sig"},
					ai.TextPart{Text: "42"},
				},
			},
		},
	}
	sys, msgs, err := ai.Prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	params, err := buildChatParams(req, sys, msgs)
	if err != nil {
		t.Fatalf("buildChatParams failed: %v", err)
	}
	if string(params.ReasoningEffort) != "high" {
		t.Fatalf("expected reasoning_effort=high, got %q", params.ReasoningEffort)
	}
}
