package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strings"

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

func NewFromToml(p ai.Provider, tomlstr string, variables map[string]any) (*Agent, error) {
	var cfg struct {
		Name      string   `toml:"name"`
		Model     string   `toml:"model"`
		MaxTokens int64    `toml:"max_tokens"`
		Prompt    string   `toml:"prompt"`
		SkillDir  string   `toml:"skill_dir"`
		Tools     []string `toml:"tools"`
	}
	err := toml.Unmarshal([]byte(tomlstr), &cfg)
	if err != nil {
		return nil, err
	}
	agent := New(p, cfg.Name, cfg.Model, cfg.MaxTokens, "", []tools.Tool{})
	for _, toolName := range cfg.Tools {
		toolDef, ok := tools.PresetTools[toolName]
		if !ok {
			return nil, fmt.Errorf("tool not found: %s", toolName)
		}
		agent.AddTool(toolDef)
	}

	if cfg.SkillDir != "" {
		err = agent.LoadSkills(cfg.SkillDir)
		if err != nil {
			return nil, err
		}
	}
	if variables == nil {
		variables = map[string]any{}
	}
	variables[KeySubAgentDescriptions] = agent.GetSubAgentDescriptions()
	variables[KeySkillDescriptions] = agent.GetSkillDescriptions()
	prompt := prompts.LoadString(cfg.Prompt, variables)
	agent.Config.Prompt = prompt
	return agent, nil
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
	tool, ok := a.toolMap[name]
	Logger.Debug("name", a.Name, "execTool", "id", id, "name", name, "msg", msg, "tool", tool, "ok", ok)
	if !ok {
		return ai.ToolResultPart{
			ToolCallID: id,
			Content:    fmt.Sprintf("Tool not found: %s", name),
			IsError:    true,
		}
	}
	response, err := tool.Function(msg, printMessage)
	if err != nil {
		return ai.ToolResultPart{ToolCallID: id, Content: err.Error(), IsError: true}
	}
	return ai.ToolResultPart{ToolCallID: id, Content: response, IsError: false}
}

func (a *Agent) GetSubAgentDescriptions() string {
	descriptions := []string{}
	// for name, subAgent := range a.SubAgents {
	// 	descriptions = append(descriptions, fmt.Sprintf("- %s: %s", name, subAgent.Description))
	// }
	return strings.Join(descriptions, "\n")
}

func (a *Agent) GetSkillDescriptions() string {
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
