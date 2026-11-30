package providers

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/chenyan/wheels/ai"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

type statusError struct {
	code int
	msg  string
}

func (e statusError) Error() string       { return e.msg }
func (e statusError) HTTPStatusCode() int { return e.code }

type flakyProvider struct {
	errs     []error
	attempts int
}

func (p *flakyProvider) Generate(_ context.Context, _ *ai.Gen) (*ai.GenOut, error) {
	i := p.attempts
	p.attempts++
	if i < len(p.errs) && p.errs[i] != nil {
		return nil, p.errs[i]
	}
	return &ai.GenOut{Text: "recovered", FinishReason: ai.FinishStop}, nil
}

func (p *flakyProvider) Stream(_ context.Context, _ *ai.Gen) (ai.StreamReader, error) {
	return nil, ai.ErrUnsupported
}

func (p *flakyProvider) GenerateImage(_ context.Context, _ *ai.Img) (*ai.ImgOut, error) {
	return nil, ai.ErrUnsupported
}

func TestResolveAgxValueAndParseModelRef(t *testing.T) {
	t.Setenv("MY_TEST_KEY", "val123")
	if got := ResolveAgxValue("env(MY_TEST_KEY)"); got != "val123" {
		t.Fatalf("got %q", got)
	}
	if got := ResolveAgxValue("  literal  "); got != "literal" {
		t.Fatalf("got %q", got)
	}
	k, m := ParseModelRef("openai/gpt-4.1")
	if k != "openai" || m != "gpt-4.1" {
		t.Fatalf("got %q %q", k, m)
	}
	k2, m2 := ParseModelRef("claude-sonnet-4")
	if k2 != "anthropic" || m2 != "claude-sonnet-4" {
		t.Fatalf("got %q %q", k2, m2)
	}
}

func TestNewProviderWithOptions_LocalNoKeyAndRedactedDebugLog(t *testing.T) {
	// Remote endpoint with empty APIKey must fail.
	if _, err := NewProviderWithOptions(ProviderOptions{
		APIBase: "https://api.openai.com/v1",
		APIKey:  "",
		Kind:    "openai",
	}); err == nil {
		t.Fatal("expected error for remote endpoint with empty api_key")
	}

	// Local loopback endpoint (e.g. Ollama) permits empty APIKey automatically.
	if _, err := NewProviderWithOptions(ProviderOptions{
		APIBase: "http://localhost:11434/v1",
		APIKey:  "",
		Kind:    "openai",
	}); err != nil {
		t.Fatalf("expected localhost without api_key to succeed, got %v", err)
	}

	// Verify DebugWriter redacts Authorization and x-api-key headers.
	var logBuf bytes.Buffer
	hc := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body: io.NopCloser(strings.NewReader(
					`{"id":"c1","object":"chat.completion","created":1,"model":"gpt-4o","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`,
				)),
			}, nil
		}),
	}
	p, err := NewProviderWithOptions(ProviderOptions{
		APIBase:     "https://api.openai.com/v1",
		APIKey:      "sk-super-secret-do-not-leak",
		Kind:        "openai",
		HTTPClient:  hc,
		DebugWriter: &logBuf,
	})
	if err != nil {
		t.Fatalf("NewProviderWithOptions failed: %v", err)
	}
	out, err := p.Generate(context.Background(), &ai.Gen{
		Model:    "gpt-4o",
		Messages: []ai.ModelMessage{ai.UserText("hi")},
	})
	if err != nil || out.Text != "ok" {
		t.Fatalf("Generate failed: out=%+v err=%v", out, err)
	}
	logged := logBuf.String()
	if strings.Contains(logged, "sk-super-secret-do-not-leak") {
		t.Fatalf("debug log leaked API key: %s", logged)
	}
	if !strings.Contains(logged, "Authorization=[REDACTED]") {
		t.Fatalf("expected redacted Authorization header in debug log: %s", logged)
	}
}

func TestRetryProvider_RetriesTransientAndSkipsNonRetryable(t *testing.T) {
	// Retries 429 and 503 then succeeds.
	fp := &flakyProvider{
		errs: []error{
			statusError{code: http.StatusTooManyRequests, msg: "rate limited"},
			statusError{code: http.StatusServiceUnavailable, msg: "overloaded"},
		},
	}
	sleeps := 0
	rp := WithRetry(fp, RetryConfig{
		MaxRetries:     3,
		InitialBackoff: time.Millisecond,
		MaxBackoff:     5 * time.Millisecond,
		Sleep: func(_ context.Context, _ time.Duration) error {
			sleeps++
			return nil
		},
	})
	out, err := rp.Generate(context.Background(), &ai.Gen{Model: "m", Prompt: "hi"})
	if err != nil || out.Text != "recovered" {
		t.Fatalf("expected recovery after retries, got out=%+v err=%v", out, err)
	}
	if fp.attempts != 3 || sleeps != 2 {
		t.Fatalf("expected 3 attempts / 2 sleeps, got %d / %d", fp.attempts, sleeps)
	}

	// Non-retryable 401 must fail immediately without retry.
	fp401 := &flakyProvider{
		errs: []error{statusError{code: http.StatusUnauthorized, msg: "bad key"}},
	}
	rp401 := WithRetry(fp401, RetryConfig{
		MaxRetries: 3,
		Sleep:      func(_ context.Context, _ time.Duration) error { return nil },
	})
	if _, err := rp401.Generate(context.Background(), &ai.Gen{Model: "m", Prompt: "hi"}); err == nil {
		t.Fatal("expected 401 error")
	}
	if fp401.attempts != 1 {
		t.Fatalf("401 should not be retried, got %d attempts", fp401.attempts)
	}

	// Context cancellation aborts retry sleep cleanly.
	ctx, cancel := context.WithCancel(context.Background())
	fpCtx := &flakyProvider{errs: []error{statusError{code: 503, msg: "down"}, statusError{code: 503, msg: "down"}}}
	rpCtx := WithRetry(fpCtx, RetryConfig{
		MaxRetries: 3,
		Sleep: func(_ context.Context, _ time.Duration) error {
			cancel()
			return ctx.Err()
		},
	})
	if _, err := rpCtx.Generate(ctx, &ai.Gen{Model: "m", Prompt: "hi"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}
