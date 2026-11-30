package providers

import (
	"context"
	"errors"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	anthsdk "github.com/anthropics/anthropic-sdk-go"
	oai "github.com/openai/openai-go"

	"github.com/chenyan/wheels/ai"
)

// RetryConfig configures exponential backoff retries for transient provider failures (429 / 5xx / network).
type RetryConfig struct {
	MaxRetries     int
	InitialBackoff time.Duration
	MaxBackoff     time.Duration
	// Sleep optionally overrides backoff waiting (primarily for deterministic tests).
	Sleep func(ctx context.Context, d time.Duration) error
}

// DefaultRetryConfig returns a production-safe retry policy (3 retries, 500ms -> 15s backoff).
func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxRetries:     3,
		InitialBackoff: 500 * time.Millisecond,
		MaxBackoff:     15 * time.Second,
	}
}

type retryProvider struct {
	next ai.Provider
	cfg  RetryConfig
}

// WithRetry wraps p with retry/backoff middleware for transient errors.
// If cfg.MaxRetries <= 0, p is returned unchanged.
func WithRetry(p ai.Provider, cfg RetryConfig) ai.Provider {
	if p == nil || cfg.MaxRetries <= 0 {
		return p
	}
	if cfg.InitialBackoff <= 0 {
		cfg.InitialBackoff = 500 * time.Millisecond
	}
	if cfg.MaxBackoff <= 0 {
		cfg.MaxBackoff = 15 * time.Second
	}
	if cfg.MaxBackoff < cfg.InitialBackoff {
		cfg.MaxBackoff = cfg.InitialBackoff
	}
	return &retryProvider{next: p, cfg: cfg}
}

func (r *retryProvider) Generate(ctx context.Context, req *ai.Gen) (*ai.GenOut, error) {
	return doWithRetry(ctx, r.cfg, func() (*ai.GenOut, error) {
		return r.next.Generate(ctx, req)
	})
}

func (r *retryProvider) Stream(ctx context.Context, req *ai.Gen) (ai.StreamReader, error) {
	return doWithRetry(ctx, r.cfg, func() (ai.StreamReader, error) {
		return r.next.Stream(ctx, req)
	})
}

func (r *retryProvider) GenerateImage(ctx context.Context, req *ai.Img) (*ai.ImgOut, error) {
	return doWithRetry(ctx, r.cfg, func() (*ai.ImgOut, error) {
		return r.next.GenerateImage(ctx, req)
	})
}

func doWithRetry[T any](ctx context.Context, cfg RetryConfig, fn func() (T, error)) (T, error) {
	var zero T
	var lastErr error
	for attempt := 0; attempt <= cfg.MaxRetries; attempt++ {
		if ctx != nil {
			if err := ctx.Err(); err != nil {
				return zero, err
			}
		}
		res, err := fn()
		if err == nil {
			return res, nil
		}
		lastErr = err
		retryable, retryAfter := isRetryableError(err)
		if !retryable || attempt == cfg.MaxRetries {
			return zero, err
		}
		wait := computeBackoff(cfg, attempt, retryAfter)
		if err := sleepWithContext(ctx, cfg.Sleep, wait); err != nil {
			return zero, err
		}
	}
	return zero, lastErr
}

func computeBackoff(cfg RetryConfig, attempt int, retryAfter time.Duration) time.Duration {
	delay := cfg.InitialBackoff
	for i := 0; i < attempt && delay < cfg.MaxBackoff; i++ {
		delay *= 2
	}
	if delay > cfg.MaxBackoff {
		delay = cfg.MaxBackoff
	}
	// Apply +-20% jitter to avoid thundering herds.
	jitter := 0.8 + rand.Float64()*0.4
	delay = time.Duration(float64(delay) * jitter)
	if retryAfter > delay {
		delay = retryAfter
	}
	if delay > cfg.MaxBackoff {
		delay = cfg.MaxBackoff
	}
	return delay
}

func sleepWithContext(ctx context.Context, custom func(context.Context, time.Duration) error, d time.Duration) error {
	if custom != nil {
		return custom(ctx, d)
	}
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	if ctx == nil {
		<-t.C
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// httpStatusCoder is an optional interface for errors exposing an HTTP status code (useful for custom providers/tests).
type httpStatusCoder interface {
	HTTPStatusCode() int
}

func isRetryableStatus(code int) bool {
	switch code {
	case http.StatusRequestTimeout,
		http.StatusConflict,
		http.StatusTooManyRequests,
		http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout,
		529: // Anthropic Overloaded
		return true
	default:
		return false
	}
}

func parseRetryAfterHeader(resp *http.Response) time.Duration {
	if resp == nil {
		return 0
	}
	raw := strings.TrimSpace(resp.Header.Get("Retry-After"))
	if raw == "" {
		return 0
	}
	if secs, err := strconv.Atoi(raw); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(raw); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

func isRetryableError(err error) (bool, time.Duration) {
	if err == nil {
		return false, 0
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ai.ErrUnsupported) {
		return false, 0
	}

	var anthErr *anthsdk.Error
	if errors.As(err, &anthErr) {
		return isRetryableStatus(anthErr.StatusCode), parseRetryAfterHeader(anthErr.Response)
	}
	var oaiErr *oai.Error
	if errors.As(err, &oaiErr) {
		return isRetryableStatus(oaiErr.StatusCode), parseRetryAfterHeader(oaiErr.Response)
	}
	var sc httpStatusCoder
	if errors.As(err, &sc) {
		return isRetryableStatus(sc.HTTPStatusCode()), 0
	}

	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true, 0
	}
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return true, 0
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "connection reset by peer") || strings.Contains(msg, "broken pipe") {
		return true, 0
	}
	return false, 0
}
