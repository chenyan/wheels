package anthropic

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	claude "github.com/anthropics/anthropic-sdk-go"
	anthopt "github.com/anthropics/anthropic-sdk-go/option"
	"github.com/chenyan/wheels/ai"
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

func TestStream_SanitizesToolNameAndClosesBody(t *testing.T) {
	sse := strings.Join([]string{
		`event: message_start`,
		`data: {"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":42,"output_tokens":0}}}`,
		``,
		`event: content_block_start`,
		`data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_1","name":"<tool_call>bash</tool_call>","input":{}}}`,
		``,
		`event: content_block_delta`,
		`data: {"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"command\":\"ls\"}"}}`,
		``,
		`event: content_block_stop`,
		`data: {"type":"content_block_stop","index":0}`,
		``,
		`event: message_delta`,
		`data: {"type":"message_delta","delta":{"stop_reason":"tool_use","stop_sequence":null},"usage":{"output_tokens":15}}`,
		``,
		`event: message_stop`,
		`data: {"type":"message_stop"}`,
		``,
	}, "\n")

	body := &trackingBody{Reader: strings.NewReader(sse)}
	httpCli := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
				Body:       body,
			}, nil
		}),
	}
	sdk := claude.NewClient(anthopt.WithAPIKey("test-key"), anthopt.WithHTTPClient(httpCli))
	cli := New(&sdk)

	reader, err := cli.Stream(context.Background(), &ai.Gen{
		Model:    "claude-sonnet-4-20250514",
		Messages: []ai.ModelMessage{ai.UserText("run ls")},
	})
	if err != nil {
		t.Fatalf("Stream failed: %v", err)
	}
	defer reader.Close()

	var toolName string
	var finish *ai.StreamFinish
	for {
		ev, err := reader.Next(context.Background())
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("Next failed: %v", err)
		}
		if ev.Kind == ai.StreamKindToolCallStart {
			toolName = ev.ToolName
		}
		if ev.Kind == ai.StreamKindFinish {
			finish = ev.Finish
		}
	}

	if !body.closed.Load() {
		t.Fatal("expected underlying HTTP body to be closed")
	}
	if toolName != "bash" {
		t.Fatalf("expected sanitized tool name 'bash', got %q", toolName)
	}
	if finish == nil || finish.Reason != ai.FinishToolCalls || finish.Usage.PromptTokens != 42 || finish.Usage.CompletionTokens != 15 {
		t.Fatalf("unexpected finish: %+v", finish)
	}
}

func TestStream_MergesMessageDeltaInputAndCacheUsage(t *testing.T) {
	sse := strings.Join([]string{
		`event: message_start`,
		`data: {"type":"message_start","message":{"id":"msg_2","type":"message","role":"assistant","content":[],"model":"claude-sonnet-4-20250514","stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":0,"output_tokens":0}}}`,
		``,
		`event: content_block_start`,
		`data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
		``,
		`event: content_block_delta`,
		`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"ok"}}`,
		``,
		`event: content_block_stop`,
		`data: {"type":"content_block_stop","index":0}`,
		``,
		`event: message_delta`,
		`data: {"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"input_tokens":120,"cache_creation_input_tokens":30,"cache_read_input_tokens":50,"output_tokens":25}}`,
		``,
		`event: message_stop`,
		`data: {"type":"message_stop"}`,
		``,
	}, "\n")

	httpCli := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
				Body:       io.NopCloser(strings.NewReader(sse)),
			}, nil
		}),
	}
	sdk := claude.NewClient(anthopt.WithAPIKey("test-key"), anthopt.WithHTTPClient(httpCli))
	cli := New(&sdk)

	reader, err := cli.Stream(context.Background(), &ai.Gen{
		Model:    "claude-sonnet-4-20250514",
		Messages: []ai.ModelMessage{ai.UserText("hi")},
	})
	if err != nil {
		t.Fatalf("Stream failed: %v", err)
	}
	defer reader.Close()

	var finish *ai.StreamFinish
	for {
		ev, err := reader.Next(context.Background())
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("Next failed: %v", err)
		}
		if ev.Kind == ai.StreamKindFinish {
			finish = ev.Finish
		}
	}
	if finish == nil {
		t.Fatal("expected finish event")
	}
	u := finish.Usage
	if u.PromptTokens != 200 || u.CacheCreationInputTokens != 30 || u.CacheReadInputTokens != 50 || u.CompletionTokens != 25 || u.TotalTokens != 225 {
		t.Fatalf("unexpected merged usage: %+v", u)
	}
	if u.UncachedInputTokens() != 120 {
		t.Fatalf("expected uncached input 120, got %d", u.UncachedInputTokens())
	}
}
