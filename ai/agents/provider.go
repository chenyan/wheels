package agents

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	anthsdk "github.com/anthropics/anthropic-sdk-go"
	anthopt "github.com/anthropics/anthropic-sdk-go/option"
	oai "github.com/openai/openai-go"
	oaiopt "github.com/openai/openai-go/option"

	"github.com/chenyan/wheels/ai"
	aianthropic "github.com/chenyan/wheels/ai/providers/anthropic"
	aiopenai "github.com/chenyan/wheels/ai/providers/openai"
)

var envRefPattern = regexp.MustCompile(`(?i)^\s*env\s*\(\s*([a-zA-Z_][a-zA-Z0-9_]*)\s*\)\s*$`)

// resolveAgxValue 将 `env(VAR_NAME)` 展开为环境变量值，否则返回原字符串（trim 后）。
func resolveAgxValue(s string) string {
	s = strings.TrimSpace(s)
	if m := envRefPattern.FindStringSubmatch(s); m != nil {
		return os.Getenv(m[1])
	}
	return s
}

// parseModelRef 解析 model：`provider/model_id` 表示对应后端与模型名；无 `/` 时默认 provider 为 anthropic，整串为 model_id。
func parseModelRef(model string) (providerKind, modelID string) {
	model = strings.TrimSpace(model)
	before, after, ok := strings.Cut(model, "/")
	if !ok {
		return "anthropic", model
	}
	return strings.ToLower(before), strings.TrimSpace(after)
}

func newProviderFromConfig(apiBase, apiKey, kind string) (ai.Provider, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("agents: api_key 解析后为空，请在配置中设置 api_key 或 env(VAR)")
	}
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "anthropic":
		opts := []anthopt.RequestOption{anthopt.WithAPIKey(apiKey)}
		if b := strings.TrimSpace(apiBase); b != "" {
			opts = append(opts, anthopt.WithBaseURL(b))
		}
		cli := anthsdk.NewClient(opts...)
		return aianthropic.New(&cli), nil
	case "openai":
		opts := []oaiopt.RequestOption{oaiopt.WithAPIKey(apiKey)}
		if b := strings.TrimSpace(apiBase); b != "" {
			opts = append(opts, oaiopt.WithBaseURL(b))
		}
		c := oai.NewClient(opts...)
		return aiopenai.New(&c), nil
	default:
		return nil, fmt.Errorf("agents: 不支持的 provider %q（仅支持 anthropic、openai）", kind)
	}
}
