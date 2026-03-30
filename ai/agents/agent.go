package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/chenyan/wheels/ai"
	"github.com/chenyan/wheels/ai/agents/skills"
	"github.com/chenyan/wheels/ai/agents/tools"
	"github.com/chenyan/wheels/ai/prompts"
	"github.com/chenyan/wheels/funcs/seqs"
	"github.com/pelletier/go-toml/v2"
)

const (
	KeySubAgentDescriptions = "agent_descriptions"
	KeySkillDescriptions    = "skill_descriptions"
)

var (
	Logger *slog.Logger = slog.Default()
)

type AgentConfig struct {
	Model     string
	MaxTokens int64
	Prompt    string
	SkillDir  string
}

type Agent struct {
	Name              string
	Config            AgentConfig
	provider          ai.Provider
	toolMap           map[string]tools.Tool
	toolDefs          []ai.ToolDef
	ContextUsage      int64
	TotalInputTokens  int64
	TotalOutputTokens int64

	history []ai.ModelMessage

	SkillLoader *skills.Loader
	SubAgents   map[string]*Agent
}

func New(p ai.Provider, name string, model string, maxTokens int64, system string, toolList []tools.Tool) *Agent {
	toolMap := seqs.ToMap(toolList, func(t tools.Tool) (string, tools.Tool) {
		return t.Name, t
	})
	tdefs := seqs.Map(toolList, func(t tools.Tool) ai.ToolDef { return t.ToAI() })
	return &Agent{
		Name:              name,
		provider:          p,
		Config:            AgentConfig{Model: model, MaxTokens: maxTokens, Prompt: system},
		toolMap:           toolMap,
		toolDefs:          tdefs,
		ContextUsage:      0,
		TotalInputTokens:  0,
		TotalOutputTokens: 0,
	}
}

// loadedAgentSpec 为 TOML 或 agx Markdown（YAML front matter）共用的字段；Prompt 为模板源字符串。
// ApiBase、ApiKey 支持字面量或 `env(VAR)`；Model 支持 `openai/model_name` 等形式，参见 [parseModelRef]。
type loadedAgentSpec struct {
	Name      string   `yaml:"name" toml:"name"`
	Model     string   `yaml:"model" toml:"model"`
	APIBase   string   `yaml:"api_base" toml:"api_base"`
	APIKey    string   `yaml:"api_key" toml:"api_key"`
	MaxTokens int64    `yaml:"max_tokens" toml:"max_tokens"`
	Prompt    string   `yaml:"prompt" toml:"prompt"`
	SkillDir  string   `yaml:"skill_dir" toml:"skill_dir"`
	Tools     []string `yaml:"tools" toml:"tools"`
}

func newFromLoadedSpec(cfg loadedAgentSpec, variables map[string]any) (*Agent, error) {
	apiBase := resolveAgxValue(cfg.APIBase)
	apiKey := resolveAgxValue(cfg.APIKey)
	kind, modelID := parseModelRef(cfg.Model)
	p, err := newProviderFromConfig(apiBase, apiKey, kind)
	if err != nil {
		return nil, err
	}
	cfg.Model = modelID

	agent := New(p, cfg.Name, cfg.Model, cfg.MaxTokens, "", []tools.Tool{})
	for _, name := range cfg.Tools {
		tdef, ok := tools.PresetTools[name]
		if !ok {
			return nil, fmt.Errorf("tool not found: %s", name)
		}
		agent.AddTool(tdef)
	}
	if cfg.SkillDir != "" {
		if err := agent.LoadSkills(cfg.SkillDir); err != nil {
			return nil, err
		}
	}
	if variables == nil {
		variables = map[string]any{}
	}
	variables[KeySubAgentDescriptions] = agent.GetSubAgentDescriptions()
	variables[KeySkillDescriptions] = agent.GetSkillDescriptions()
	agent.Config.Prompt = prompts.LoadString(cfg.Prompt, variables)
	return agent, nil
}

func NewFromToml(tomlstr string, variables map[string]any) (*Agent, error) {
	var cfg loadedAgentSpec
	if err := toml.Unmarshal([]byte(tomlstr), &cfg); err != nil {
		return nil, err
	}
	return newFromLoadedSpec(cfg, variables)
}

// NewFromFile 从 agx 风格 Markdown（YAML front matter + 可选正文作 prompt 模板）加载 Agent，语义与 [NewFromToml] 相同。
func NewFromFile(filename string, variables map[string]any) (*Agent, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}
	meta, body, err := prompts.ParseDoc(string(data), prompts.MetaYAMLParser[loadedAgentSpec])
	if err != nil {
		return nil, err
	}
	cfg := *meta
	if cfg.Prompt == "" {
		cfg.Prompt = body
	}
	return newFromLoadedSpec(cfg, variables)
}

func (a *Agent) GetPrompt() string {
	return a.Config.Prompt
}

func (a *Agent) genRequest(msgs *[]ai.ModelMessage) *ai.Gen {
	req := &ai.Gen{
		Model:      a.Config.Model,
		System:     a.Config.Prompt,
		Messages:   *msgs,
		Tools:      a.toolDefs,
		ToolChoice: ai.ToolChoice{Kind: ai.ToolChoiceAuto},
	}
	if a.Config.MaxTokens > 0 {
		req.MaxTokens = &a.Config.MaxTokens
	}
	return req
}

func (a *Agent) applyUsage(u ai.Usage) {
	a.ContextUsage = u.PromptTokens
	a.TotalInputTokens += u.PromptTokens
	a.TotalOutputTokens += u.CompletionTokens
}

// Post 非流式调用底层 [ai.Provider.Generate]。
func (a *Agent) Post(ctx context.Context, msgs *[]ai.ModelMessage) (*ai.GenOut, error) {
	out, err := a.provider.Generate(ctx, a.genRequest(msgs))
	if err != nil {
		return nil, err
	}
	a.applyUsage(out.Usage)
	return out, nil
}

// PostStreaming 使用 [ai.Provider.Stream]；在收到文本增量时回调 onTextDelta，返回聚合后的 [ai.GenOut]（与非流式语义一致，便于处理 tool_calls）。
func (a *Agent) PostStreaming(
	ctx context.Context,
	msgs *[]ai.ModelMessage,
	onTextDelta func(delta string),
) (*ai.GenOut, error) {
	reader, err := a.provider.Stream(ctx, a.genRequest(msgs))
	if err != nil {
		return nil, err
	}
	var final *ai.GenOut
	for {
		ev, err := reader.Next(ctx)
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, err
		}
		switch ev.Kind {
		case ai.StreamKindTextDelta:
			if onTextDelta != nil && ev.Text != "" {
				onTextDelta(ev.Text)
			}
		case ai.StreamKindFinish:
			if ev.Finish != nil {
				if ev.Finish.Out != nil {
					final = ev.Finish.Out
				}
				a.applyUsage(ev.Finish.Usage)
			}
		case ai.StreamKindError:
			if ev.Err != nil {
				return nil, ev.Err
			}
		}
	}
	if final == nil {
		return nil, fmt.Errorf("agents: stream ended without finish payload")
	}
	return final, nil
}

func (a *Agent) AddTool(tool tools.Tool) {
	if _, ok := a.toolMap[tool.Name]; ok {
		Logger.Debug("tool already exists, overwriting", "name", tool.Name)
		a.toolDefs = seqs.Filter(a.toolDefs, func(d ai.ToolDef) bool {
			return d.Name != tool.Name
		})
	}
	a.toolDefs = append(a.toolDefs, tool.ToAI())
	a.toolMap[tool.Name] = tool
}

func (a *Agent) ExecTool(id string, name string, msg json.RawMessage, printMessage func(message string)) ai.ToolResultPart {
	tdef, ok := a.toolMap[name]
	Logger.Debug("name", a.Name, "execTool", "id", id, "name", name, "msg", msg, "tool", tdef, "ok", ok)
	if !ok {
		return ai.ToolResultPart{ToolCallID: id, Content: fmt.Sprintf("Tool not found: %s", name), IsError: true}
	}
	s, err := tdef.Function(msg, printMessage)
	if err != nil {
		return ai.ToolResultPart{ToolCallID: id, Content: err.Error(), IsError: true}
	}
	return ai.ToolResultPart{ToolCallID: id, Content: s, IsError: false}
}

func (a *Agent) GetSubAgentDescriptions() string {
	// SubAgents 未实现列举时保持空串，供 prompt 模板占位。
	return ""
}

func (a *Agent) GetSkillDescriptions() string {
	if a.SkillLoader == nil {
		return "(no skills loaded)"
	}
	return a.SkillLoader.GetDescriptions()
}

func (a *Agent) LoadSkills(dir string) error {
	a.SkillLoader = skills.NewLoader(dir)
	return a.SkillLoader.Load()
}

func (a *Agent) Loop(maxTurns int, resetHistory bool) {
	if resetHistory {
		a.history = []ai.ModelMessage{}
	}

	for i := 0; i < maxTurns; i++ {
	}

}
