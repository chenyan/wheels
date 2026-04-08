package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/chenyan/wheels/ai"
	"github.com/chenyan/wheels/ai/agents/skills"
	"github.com/chenyan/wheels/ai/agents/tools"
	"github.com/chenyan/wheels/ai/prompts"
	"github.com/chenyan/wheels/ai/providers"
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
	Model           string
	MaxOutputTokens int64
	Prompt          string
	SkillDir        string
}

type Agent struct {
	Name              string
	Config            AgentConfig
	provider          ai.Provider
	toolMap           map[string]tools.Tool
	toolDefs          []ai.ToolDef
	Compactor         Compactor
	ModelContextSize  int64
	ContextUsage      int64
	ContextUsageRatio float64
	ContextRemaining  int64
	TotalInputTokens  int64
	TotalOutputTokens int64

	history []ai.ModelMessage

	SkillLoader *skills.Loader
	SubAgents   map[string]*Agent
}

type LoopOptions struct {
	// ResetHistory 清空会话历史后再执行本轮 loop。
	ResetHistory bool
	// MaxTurns 最大模型往返轮次（assistant 生成一次计一轮）；<=0 时使用默认值。
	MaxTurns int
	// MaxToolCalls 最大工具调用次数；<=0 表示不限制。
	MaxToolCalls int
	// MaxToolResultChars 对每个工具结果做截断，避免上下文膨胀；<=0 表示不截断。
	MaxToolResultChars int
	// Input 可选的起始输入消息，会在执行前 append 到 history。
	Input *ai.ModelMessage
	// History 可选的外部会话历史；为空时使用 Agent 内部 history。
	History *[]ai.ModelMessage
	// OnTextDelta 流式文本增量回调（来自模型）。
	OnTextDelta func(delta string)
	// OnToolCall 每次解析到工具调用时回调（含 JSON 参数）。
	OnToolCall func(toolName string, arguments json.RawMessage)
	// OnToolData 工具流式数据回调。
	OnToolData func(toolName string, data string)
	// OnToolError 工具执行出错时回调（含 IsError=true 的 content）。
	// 若不设置，则错误只会写入历史消息。
	OnToolError func(toolName string, content string)
	// OnToolDone 单次工具执行结束（已得到结果）后回调。
	OnToolDone func(toolName string)
	// OnHitlMarker 当本轮模型未发起工具调用（FinishReason != tool_calls），且助手文本中含合法
	// `<hitl>...</hitl>` 块（JSON 与 tui_input 同形）时调用；返回的用户回复将作为 user 消息追加并进入下一轮。
	// 与 tui_input 工具优先：若本轮走 tool_calls 路径则不会触发此回调。
	OnHitlMarker func(tools.TUIInputInput) (reply string, err error)
}

type LoopResult struct {
	Text         string
	FinishReason ai.FinishReason
	Turns        int
	ToolCalls    int
	LastMessage  *ai.ModelMessage
	HitTurnLimit bool
	HitToolLimit bool
}

func New(p ai.Provider, name string, model string, maxOutputTokens int64, system string, toolList []tools.Tool) *Agent {
	toolMap := seqs.ToMap(toolList, func(t tools.Tool) (string, tools.Tool) {
		return t.Name, t
	})
	tdefs := seqs.Map(toolList, func(t tools.Tool) ai.ToolDef { return t.ToAI() })
	return &Agent{
		Name:              name,
		provider:          p,
		Config:            AgentConfig{Model: model, MaxOutputTokens: maxOutputTokens, Prompt: system},
		toolMap:           toolMap,
		toolDefs:          tdefs,
		ModelContextSize:  inferModelContextSize(model),
		ContextUsage:      0,
		ContextUsageRatio: 0,
		ContextRemaining:  0,
		TotalInputTokens:  0,
		TotalOutputTokens: 0,
	}
}

// inferModelContextSize 根据模型名猜测上下文长度（prompt 窗口），用于展示与 compact 触发比例。
// 无法识别时返回 0：此时不应用 max_output_tokens 作为分母（那是单次生成长度上限，与上下文窗口无关）。
func inferModelContextSize(model string) int64 {
	m := strings.ToLower(strings.TrimSpace(model))
	if m == "" {
		return 0
	}

	// Common model context windows across OpenAI / Anthropic / compatible providers.
	switch {
	case strings.Contains(m, "gpt-5"):
		return 400000
	case strings.Contains(m, "gpt-4.1"), strings.Contains(m, "gpt-4o"), strings.Contains(m, "o1"), strings.Contains(m, "o3"):
		return 128000
	case strings.Contains(m, "gpt-4"), strings.Contains(m, "gpt-3.5"):
		return 128000
	case strings.Contains(m, "claude-3-7"), strings.Contains(m, "claude-sonnet-4"), strings.Contains(m, "claude-opus-4"):
		return 200000
	case strings.Contains(m, "claude-3-5"), strings.Contains(m, "claude-3"), strings.Contains(m, "claude-sonnet"), strings.Contains(m, "claude-opus"), strings.Contains(m, "claude-haiku"):
		return 200000
	case strings.Contains(m, "deepseek"), strings.Contains(m, "qwen"), strings.Contains(m, "kimi"), strings.Contains(m, "gemini"):
		// For many compatible APIs these are commonly configured at >= 128k.
		return 128000
	default:
		return 0
	}
}

// loadedAgentSpec 为 TOML 或 agx Markdown（YAML front matter）共用的字段；Prompt 为模板源字符串。
// ApiBase、ApiKey 支持字面量或 `env(VAR)`；Model 支持 `openai/model_name` 等形式，参见 [parseModelRef]。
type loadedAgentSpec struct {
	Name            string `yaml:"name" toml:"name"`
	Model           string `yaml:"model" toml:"model"`
	APIBase         string `yaml:"api_base" toml:"api_base"`
	APIKey          string `yaml:"api_key" toml:"api_key"`
	MaxOutputTokens int64  `yaml:"max_output_tokens" toml:"max_output_tokens"`
	// ContextWindow 模型上下文窗口（token），用于用量比例与状态栏分母；无法从模型名推断时请在此填写。
	ContextWindow int64 `yaml:"context_window" toml:"context_window"`
	// Deprecated: keep for backward compatibility with existing max_tokens configs.
	MaxTokens int64    `yaml:"max_tokens" toml:"max_tokens"`
	Prompt    string   `yaml:"prompt" toml:"prompt"`
	SkillDir  string   `yaml:"skill_dir" toml:"skill_dir"`
	Tools     []string `yaml:"tools" toml:"tools"`
}

func newFromLoadedSpec(cfg loadedAgentSpec, variables map[string]any) (*Agent, error) {
	apiBase := providers.ResolveAgxValue(cfg.APIBase)
	apiKey := providers.ResolveAgxValue(cfg.APIKey)
	kind, modelID := providers.ParseModelRef(providers.ResolveAgxValue(cfg.Model))
	p, err := providers.NewProvider(apiBase, apiKey, kind)
	if err != nil {
		return nil, err
	}
	cfg.Model = modelID
	if cfg.MaxOutputTokens <= 0 {
		cfg.MaxOutputTokens = cfg.MaxTokens
	}

	agent := New(p, cfg.Name, cfg.Model, cfg.MaxOutputTokens, "", []tools.Tool{})
	if cfg.ContextWindow > 0 {
		agent.ModelContextSize = cfg.ContextWindow
	}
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
	if a.Config.MaxOutputTokens > 0 {
		req.MaxTokens = &a.Config.MaxOutputTokens
	}
	return req
}

func (a *Agent) applyUsage(u ai.Usage) {
	if u.TotalTokens == 0 {
		u.TotalTokens = u.PromptTokens + u.CompletionTokens
	}
	a.ContextUsage = u.PromptTokens
	a.TotalInputTokens += u.PromptTokens
	a.TotalOutputTokens += u.CompletionTokens
	if a.ModelContextSize > 0 {
		a.ContextUsageRatio = float64(a.ContextUsage) / float64(a.ModelContextSize)
		a.ContextRemaining = max(a.ModelContextSize-a.ContextUsage, 0)
	} else {
		a.ContextUsageRatio = 0
		a.ContextRemaining = 0
	}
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

func (a *Agent) SetCompactor(c Compactor) {
	a.Compactor = c
}

func (a *Agent) ExecTool(id string, name string, msg json.RawMessage, onData func(data string)) ai.ToolResultPart {
	tdef, ok := a.toolMap[name]
	Logger.Debug("name", a.Name, "execTool", "id", id, "name", name, "msg", msg, "tool", tdef, "ok", ok)
	if !ok {
		return ai.ToolResultPart{ToolCallID: id, Content: fmt.Sprintf("Tool not found: %s", name), IsError: true}
	}
	s, err := tdef.Function(msg, onData)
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
	_, _ = a.RunLoop(context.Background(), LoopOptions{
		ResetHistory: resetHistory,
		MaxTurns:     maxTurns,
	})
}

func (a *Agent) RunLoop(ctx context.Context, opts LoopOptions) (*LoopResult, error) {
	const defaultMaxTurns = 32

	history := &a.history
	if opts.History != nil {
		history = opts.History
	}

	if opts.ResetHistory {
		*history = []ai.ModelMessage{}
	}
	if opts.Input != nil {
		*history = append(*history, *opts.Input)
	}

	maxTurns := opts.MaxTurns
	if maxTurns <= 0 {
		maxTurns = defaultMaxTurns
	}

	result := &LoopResult{}
	for turn := 0; turn < maxTurns; turn++ {
		if a.Compactor != nil {
			if err := a.Compactor.BeforeModelCall(ctx, a, history); err != nil {
				return result, err
			}
		}
		resp, err := a.PostStreaming(ctx, history, opts.OnTextDelta)
		if err != nil {
			return result, err
		}
		result.Turns++
		result.FinishReason = resp.FinishReason
		result.Text = resp.Text
		result.LastMessage = resp.Message

		if resp.Message != nil {
			*history = append(*history, *resp.Message)
		}

		if resp.FinishReason != ai.FinishToolCalls {
			if opts.OnHitlMarker != nil && resp.Message != nil {
				text := assistantMessageText(resp.Message)
				if in, ok := TryHitlMarker(text); ok {
					reply, err := opts.OnHitlMarker(in)
					if err != nil {
						return result, err
					}
					stripHitlFromLastAssistant(history)
					*history = append(*history, ai.ModelMessage{
						Role: ai.RoleUser,
						Parts: []ai.ContentPart{
							ai.TextPart{Text: reply},
						},
					})
					continue
				}
			}
			return result, nil
		}

		var toolParts []ai.ContentPart
		if resp.Message != nil {
			for _, p := range resp.Message.Parts {
				call, ok := p.(ai.ToolCallPart)
				if !ok {
					continue
				}
				if opts.MaxToolCalls > 0 && result.ToolCalls >= opts.MaxToolCalls {
					result.HitToolLimit = true
					return result, nil
				}
				if opts.OnToolCall != nil {
					opts.OnToolCall(call.Name, call.Arguments)
				}

				tr := a.ExecTool(call.ID, call.Name, call.Arguments, func(data string) {
					if opts.OnToolData != nil {
						opts.OnToolData(call.Name, data)
					}
				})
				if a.Compactor != nil {
					tr = a.Compactor.CompactToolResult(a, tr)
				}
				result.ToolCalls++

				if opts.MaxToolResultChars > 0 && len(tr.Content) > opts.MaxToolResultChars {
					tr.Content = tr.Content[:opts.MaxToolResultChars]
				}
				if tr.IsError && opts.OnToolError != nil {
					opts.OnToolError(call.Name, tr.Content)
				}
				if opts.OnToolDone != nil {
					opts.OnToolDone(call.Name)
				}
				toolParts = append(toolParts, tr)
			}
		}

		if len(toolParts) == 0 {
			return result, fmt.Errorf("agents: finish_reason=tool_calls but no tool call parts found")
		}
		*history = append(*history, ai.ModelMessage{Role: ai.RoleUser, Parts: toolParts})
	}

	result.HitTurnLimit = true
	return result, nil
}
