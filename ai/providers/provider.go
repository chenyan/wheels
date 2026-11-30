package providers

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	anthsdk "github.com/anthropics/anthropic-sdk-go"
	anthopt "github.com/anthropics/anthropic-sdk-go/option"
	oai "github.com/openai/openai-go"
	oaiopt "github.com/openai/openai-go/option"

	"github.com/chenyan/wheels/ai"
	aianthropic "github.com/chenyan/wheels/ai/providers/anthropic"
	aiopenai "github.com/chenyan/wheels/ai/providers/openai"
	"github.com/chenyan/wheels/flow"
)

var envRefPattern = regexp.MustCompile(`(?i)^\s*env\s*\(\s*([a-zA-Z_][a-zA-Z0-9_]*)\s*\)\s*$`)
var (
	Verbose    = false
	VerboseLog = slog.New(slog.NewTextHandler(os.Stderr, nil))
)

func init() {
	Verbose = flow.GetenvOr("VERBOSE", "false") == "true"
}

// ProviderOptions configures provider instantiation cleanly without relying on mutable package globals.
type ProviderOptions struct {
	APIBase string
	APIKey  string
	Kind    string
	// AllowEmptyAPIKey permits connecting without an API key (e.g. local Ollama / vLLM / LM Studio).
	// Local loopback APIBase URLs (localhost / 127.0.0.1 / ::1) also permit an empty APIKey automatically.
	AllowEmptyAPIKey bool
	// HTTPClient optionally supplies a custom HTTP client (timeouts, proxy, transport, tests).
	HTTPClient *http.Client
	// DebugWriter when non-nil logs HTTP request/response metadata with sensitive headers redacted.
	// If nil and Verbose is true, logs to os.Stderr (never os.Stdout, to avoid corrupting TUI/pipes).
	DebugWriter io.Writer
	// Retry when MaxRetries > 0 wraps the created provider with exponential backoff retries.
	Retry RetryConfig
}

// ResolveAgxValue 将 `env(VAR_NAME)` 展开为环境变量值，否则返回原字符串（trim 后）。
func ResolveAgxValue(s string) string {
	s = strings.TrimSpace(s)
	if m := envRefPattern.FindStringSubmatch(s); m != nil {
		return os.Getenv(m[1])
	}
	return s
}

// ParseModelRef 解析 model：`provider/model_id` 表示对应后端与模型名；无 `/` 时默认 provider 为 anthropic，整串为 model_id。
func ParseModelRef(model string) (providerKind, modelID string) {
	model = strings.TrimSpace(model)
	before, after, ok := strings.Cut(model, "/")
	if !ok {
		return "anthropic", model
	}
	return strings.ToLower(before), strings.TrimSpace(after)
}

func isLocalAPIBase(apiBase string) bool {
	u, err := url.Parse(strings.TrimSpace(apiBase))
	if err != nil {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}

var sensitiveHeaders = map[string]bool{
	"authorization":       true,
	"x-api-key":           true,
	"api-key":             true,
	"proxy-authorization": true,
	"cookie":              true,
	"set-cookie":          true,
}

type redactingDebugTransport struct {
	base   http.RoundTripper
	writer io.Writer
	prefix string
}

func (t *redactingDebugTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	start := time.Now()
	fmt.Fprintf(t.writer, "%s-> %s %s headers=%s\n", t.prefix, req.Method, req.URL.String(), formatRedactedHeaders(req.Header))
	resp, err := base.RoundTrip(req)
	dur := time.Since(start).Round(time.Millisecond)
	if err != nil {
		fmt.Fprintf(t.writer, "%s<- ERR %s (%v): %v\n", t.prefix, req.URL.String(), dur, err)
		return nil, err
	}
	fmt.Fprintf(t.writer, "%s<- %d %s (%v)\n", t.prefix, resp.StatusCode, req.URL.String(), dur)
	return resp, nil
}

func formatRedactedHeaders(h http.Header) string {
	if len(h) == 0 {
		return "{}"
	}
	keys := make([]string, 0, len(h))
	for k := range h {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		if sensitiveHeaders[strings.ToLower(k)] {
			parts = append(parts, k+"=[REDACTED]")
			continue
		}
		parts = append(parts, k+"="+strings.Join(h.Values(k), ","))
	}
	return "{" + strings.Join(parts, "; ") + "}"
}

func buildProviderHTTPClient(base *http.Client, debugWriter io.Writer, prefix string) *http.Client {
	if debugWriter == nil && Verbose {
		debugWriter = os.Stderr
	}
	if base == nil && debugWriter == nil {
		return nil
	}
	var cli http.Client
	if base != nil {
		cli = *base
	}
	if debugWriter != nil {
		cli.Transport = &redactingDebugTransport{
			base:   cli.Transport,
			writer: debugWriter,
			prefix: prefix,
		}
	}
	return &cli
}

// NewProvider 构造默认 Provider（兼容既有签名）。
func NewProvider(apiBase, apiKey, kind string) (ai.Provider, error) {
	return NewProviderWithOptions(ProviderOptions{
		APIBase: apiBase,
		APIKey:  apiKey,
		Kind:    kind,
	})
}

// NewProviderWithOptions 使用结构化选项构造 Provider，支持本地无 Key 端点、自定义 HTTPClient、脱敏调试日志及自动重试。
func NewProviderWithOptions(opt ProviderOptions) (ai.Provider, error) {
	apiBase := strings.TrimSpace(opt.APIBase)
	apiKey := strings.TrimSpace(opt.APIKey)
	if apiKey == "" && !opt.AllowEmptyAPIKey && !isLocalAPIBase(apiBase) {
		return nil, fmt.Errorf("providers: api_key 解析后为空，请在配置中设置 api_key 或 env(VAR)")
	}
	kind := strings.ToLower(strings.TrimSpace(opt.Kind))

	var p ai.Provider
	switch kind {
	case "anthropic":
		opts := []anthopt.RequestOption{}
		if apiKey != "" {
			opts = append(opts, anthopt.WithAPIKey(apiKey))
		} else {
			opts = append(opts, anthopt.WithAPIKey("local-no-key"))
		}
		if hc := buildProviderHTTPClient(opt.HTTPClient, opt.DebugWriter, "anthropic-http "); hc != nil {
			opts = append(opts, anthopt.WithHTTPClient(hc))
		}
		if apiBase != "" {
			opts = append(opts, anthopt.WithBaseURL(apiBase))
		}
		cli := anthsdk.NewClient(opts...)
		p = aianthropic.New(&cli)
	case "openai":
		opts := []oaiopt.RequestOption{}
		if apiKey != "" {
			opts = append(opts, oaiopt.WithAPIKey(apiKey))
		} else {
			opts = append(opts, oaiopt.WithAPIKey("local-no-key"))
		}
		if hc := buildProviderHTTPClient(opt.HTTPClient, opt.DebugWriter, "openai-http "); hc != nil {
			opts = append(opts, oaiopt.WithHTTPClient(hc))
		}
		if apiBase != "" {
			opts = append(opts, oaiopt.WithBaseURL(apiBase))
		}
		c := oai.NewClient(opts...)
		p = aiopenai.New(&c)
	default:
		return nil, fmt.Errorf("providers: 不支持的 provider %q（仅支持 anthropic、openai）", opt.Kind)
	}

	if opt.Retry.MaxRetries > 0 {
		p = WithRetry(p, opt.Retry)
	}
	return p, nil
}
