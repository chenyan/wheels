package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/chenyan/wheels/ai"
	"github.com/chenyan/wheels/ai/agents/memory"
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
	Logo            string
	SkillDir        string
	CacheSystem     bool
	CacheTools      bool
	ThinkingBudget  int64
	ReasoningEffort string
}

type Agent struct {
	Name                     string
	Config                   AgentConfig
	provider                 ai.Provider
	toolMap                  map[string]tools.Tool
	toolDefs                 []ai.ToolDef
	Compactor                Compactor
	usageMu                  sync.RWMutex
	ModelContextSize         int64
	ContextUsage             int64
	ContextUsageRatio        float64
	ContextRemaining         int64
	TotalInputTokens         int64
	TotalOutputTokens        int64
	TotalCacheCreationTokens int64
	TotalCacheReadTokens     int64
	TotalReasoningTokens     int64
	usageByModel             map[string]ai.Usage

	history []ai.ModelMessage

	// Workspace memory (see [memory.SyncConfig] / [memory.InjectMode]).
	memoryInjectMode      memory.InjectMode
	memorySystemMemory    string // BuildMemoryLines or full BuildMemoryPrompt for system
	memoryUserIndex       string // MEMORY.md block for first user message when InjectSplit
	memoryWorkdir         string // absolute workdir used for memory sync and auto extraction
	AsyncMemory           bool   // true 时 RunLoop 结束后的记忆提取与 Dream 放入后台 goroutine 执行
	MemoryAsyncTimeout    time.Duration
	memoryCursorMu        sync.Mutex
	lastExtractedMsgCount int
	memoryRunMu           sync.Mutex
	memoryWG              sync.WaitGroup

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
	// OnThinkingDelta 流式思考增量回调（如 Claude Extended Thinking）。
	OnThinkingDelta func(delta string)
	// OnToolCall 每次解析到工具调用时回调（含 JSON 参数）。
	OnToolCall func(toolName string, arguments json.RawMessage)
	// OnToolData 工具流式数据回调。
	OnToolData func(toolName string, data string)
	// OnToolError 工具执行出错时回调（含 IsError=true 的 content）。
	// 若不设置，则错误只会写入历史消息。
	OnToolError func(toolName string, content string)
	// OnToolDone 单次工具执行结束（已得到结果）后回调。content 为写入历史的工具返回（可能已 Compact / MaxToolResultChars 截断）；
	// isError 为 true 时与 OnToolError 同时触发，UI 侧通常仅应用 OnToolError 展示错误，勿再重复 content。
	OnToolDone func(toolName string, content string, isError bool)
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
	// Usage 为本次 RunLoop 同步产生的总 Token 开销（含主循环、自动压缩与 SubAgent 委派，不含后台异步记忆）。
	Usage ai.Usage
	// UsageByModel 按模型名分桶记录本次 RunLoop 的 Token 开销，便于多模型混用时精确计费。
	UsageByModel map[string]ai.Usage
}

// UsageSnapshot 是 Agent 用量与上下文占用的并发安全快照。
type UsageSnapshot struct {
	ModelContextSize         int64
	ContextUsage             int64
	ContextUsageRatio        float64
	ContextRemaining         int64
	TotalInputTokens         int64
	TotalOutputTokens        int64
	TotalCacheCreationTokens int64
	TotalCacheReadTokens     int64
	TotalReasoningTokens     int64
	ByModel                  map[string]ai.Usage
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

type modelContextRule struct {
	substring   string
	wordBounded bool
	size        int64
}

var (
	customModelContextMu    sync.RWMutex
	customModelContextSizes = map[string]int64{}

	defaultModelContextRules = []modelContextRule{
		{substring: "gpt-4.1", size: 1000000},
		{substring: "gemini-3", size: 1000000},
		{substring: "gemini-2", size: 1000000},
		{substring: "gemini-1.5", size: 1000000},
		{substring: "gpt-5", size: 400000},
		{substring: "o1-mini", wordBounded: true, size: 128000},
		{substring: "o1-preview", wordBounded: true, size: 128000},
		{substring: "o3", wordBounded: true, size: 200000},
		{substring: "o4", wordBounded: true, size: 200000},
		{substring: "o1", wordBounded: true, size: 200000},
		{substring: "claude-3-7", size: 200000},
		{substring: "claude-sonnet-4", size: 200000},
		{substring: "claude-opus-4", size: 200000},
		{substring: "claude-haiku-4", size: 200000},
		{substring: "claude-3-5", size: 200000},
		{substring: "claude-3", size: 200000},
		{substring: "claude-sonnet", size: 200000},
		{substring: "claude-opus", size: 200000},
		{substring: "claude-haiku", size: 200000},
		{substring: "gpt-4o", size: 128000},
		{substring: "gpt-4-turbo", size: 128000},
		{substring: "gpt-4-0125", size: 128000},
		{substring: "gpt-4-1106", size: 128000},
		{substring: "gpt-4-vision", size: 128000},
		{substring: "gpt-4-32k", size: 32768},
		{substring: "gpt-4", size: 8192},
		{substring: "gpt-3.5", size: 16385},
		{substring: "deepseek", size: 128000},
		{substring: "qwen", size: 128000},
		{substring: "kimi", size: 128000},
		{substring: "gemini", size: 128000},
	}
)

func isASCIIAlnum(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func matchWordBounded(s, sub string) bool {
	if sub == "" {
		return false
	}
	for offset := 0; offset <= len(s)-len(sub); {
		idx := strings.Index(s[offset:], sub)
		if idx < 0 {
			return false
		}
		start := offset + idx
		end := start + len(sub)
		leftOK := start == 0 || !isASCIIAlnum(s[start-1])
		rightOK := end == len(s) || !isASCIIAlnum(s[end])
		if leftOK && rightOK {
			return true
		}
		offset = start + 1
	}
	return false
}

// RegisterModelContextSize 注册或覆盖特定模型名（精确匹配，大小写不敏感）的上下文窗口大小。
func RegisterModelContextSize(model string, contextWindow int64) {
	key := strings.ToLower(strings.TrimSpace(model))
	if key == "" || contextWindow <= 0 {
		return
	}
	customModelContextMu.Lock()
	customModelContextSizes[key] = contextWindow
	customModelContextMu.Unlock()
}

// inferModelContextSize 根据模型名推断上下文长度（prompt 窗口），用于展示与 compact 触发比例。
// 优先命中 [RegisterModelContextSize] 注册项；无法识别时返回 0。
func inferModelContextSize(model string) int64 {
	m := strings.ToLower(strings.TrimSpace(model))
	if m == "" {
		return 0
	}
	customModelContextMu.RLock()
	if sz, ok := customModelContextSizes[m]; ok {
		customModelContextMu.RUnlock()
		return sz
	}
	customModelContextMu.RUnlock()

	for _, rule := range defaultModelContextRules {
		if rule.wordBounded {
			if matchWordBounded(m, rule.substring) {
				return rule.size
			}
			continue
		}
		if strings.Contains(m, rule.substring) {
			return rule.size
		}
	}
	return 0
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
	Logo      string   `yaml:"logo" toml:"logo"`
	SkillDir  string   `yaml:"skill_dir" toml:"skill_dir"`
	Tools     []string `yaml:"tools" toml:"tools"`
	// MemoryWorkdir 非空时，在加载完成后对 [Agent.SyncMemoryFromWorkdirWithConfig] 调用；支持模板变量（如 "{{workdir}}"）。
	MemoryWorkdir string `yaml:"memory_workdir" toml:"memory_workdir"`
	// MemoryInject: "split"（默认，与 Claude Code 主会话一致：system 仅行为说明，MEMORY.md 走首条 user）或 "combined"（全文进 system）。
	MemoryInject string `yaml:"memory_inject" toml:"memory_inject"`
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
			Logger.Warn("tool not found, skipping", "agent", cfg.Name, "tool", name)
			continue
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
	renderedPrompt, err := prompts.RenderString(cfg.Prompt, variables)
	if err != nil {
		return nil, fmt.Errorf("agents: render prompt for %q: %w", cfg.Name, err)
	}
	renderedLogo, err := prompts.RenderString(cfg.Logo, variables)
	if err != nil {
		return nil, fmt.Errorf("agents: render logo for %q: %w", cfg.Name, err)
	}
	renderedMW, err := prompts.RenderString(cfg.MemoryWorkdir, variables)
	if err != nil {
		return nil, fmt.Errorf("agents: render memory_workdir for %q: %w", cfg.Name, err)
	}
	agent.Config.Prompt = renderedPrompt
	agent.Config.Logo = renderedLogo
	mw := strings.TrimSpace(renderedMW)
	if mw != "" {
		syncCfg := memory.DefaultSyncConfig()
		syncCfg.Mode = memory.ParseInjectMode(cfg.MemoryInject)
		if err := agent.SyncMemoryFromWorkdirWithConfig(mw, syncCfg); err != nil {
			return nil, err
		}
	}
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

// SyncMemoryFromWorkdir loads workspace memory using [memory.DefaultSyncConfig] (InjectSplit: system = instructions, MEMORY.md → first user message in [RunLoop]).
// Pass empty workdir to clear. Respects [memory.MemoryEnabled] and AGX_DISABLE_MEMORY.
func (a *Agent) SyncMemoryFromWorkdir(workdir string) error {
	return a.SyncMemoryFromWorkdirWithConfig(workdir, memory.DefaultSyncConfig())
}

// SyncMemoryFromWorkdirWithConfig loads `.agx/memory` per [memory.SyncConfig]: Combined puts [memory.BuildMemoryPrompt] in system; Split puts [memory.BuildMemoryLines] in system and the index in [Agent.MemoryUserIndexMessage] for RunLoop injection.
func (a *Agent) SyncMemoryFromWorkdirWithConfig(workdir string, cfg memory.SyncConfig) error {
	workdir = strings.TrimSpace(workdir)
	a.memorySystemMemory = ""
	a.memoryUserIndex = ""
	a.memoryInjectMode = memory.InjectSplit
	a.memoryWorkdir = ""
	if workdir == "" || !memory.MemoryEnabled() {
		return nil
	}
	if err := memory.EnsureMemoryDir(workdir); err != nil {
		return err
	}
	a.memoryInjectMode = cfg.Mode
	a.memoryWorkdir = workdir
	if cfg.Mode == memory.InjectCombined {
		s, err := memory.BuildMemoryPrompt(workdir, cfg.Prompt)
		if err != nil {
			return err
		}
		a.memorySystemMemory = s
		return nil
	}
	inst, idx, err := memory.BuildMemoryParts(workdir, cfg.Prompt)
	if err != nil {
		return err
	}
	a.memorySystemMemory = inst
	a.memoryUserIndex = idx
	return nil
}

// MemoryUserIndexMessage returns the MEMORY.md user-context block when [memory.InjectSplit] is active; empty otherwise.
func (a *Agent) MemoryUserIndexMessage() string {
	if a.memoryInjectMode != memory.InjectSplit {
		return ""
	}
	return a.memoryUserIndex
}

func (a *Agent) genRequest(msgs *[]ai.ModelMessage) *ai.Gen {
	system := a.Config.Prompt
	if a.memorySystemMemory != "" {
		if system != "" {
			system = system + "\n\n"
		}
		system += a.memorySystemMemory
	}
	req := &ai.Gen{
		Model:           a.Config.Model,
		System:          system,
		Messages:        *msgs,
		Tools:           a.toolDefs,
		ToolChoice:      ai.ToolChoice{Kind: ai.ToolChoiceAuto},
		CacheSystem:     a.Config.CacheSystem,
		CacheTools:      a.Config.CacheTools,
		ReasoningEffort: a.Config.ReasoningEffort,
	}
	if a.Config.MaxOutputTokens > 0 {
		req.MaxTokens = &a.Config.MaxOutputTokens
	}
	if a.Config.ThinkingBudget > 0 {
		tb := a.Config.ThinkingBudget
		req.ThinkingBudget = &tb
	}
	return req
}

type runUsageCtxKey struct{}

type runUsageCollector struct {
	mu      sync.Mutex
	total   ai.Usage
	byModel map[string]ai.Usage
}

func (c *runUsageCollector) add(model string, u ai.Usage) {
	if c == nil || isZeroUsage(u) {
		return
	}
	u = u.Normalized()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.total = c.total.Add(u)
	if c.byModel == nil {
		c.byModel = map[string]ai.Usage{}
	}
	c.byModel[model] = c.byModel[model].Add(u)
}

func (c *runUsageCollector) snapshot() (ai.Usage, map[string]ai.Usage) {
	if c == nil {
		return ai.Usage{}, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.byModel) == 0 {
		return c.total, nil
	}
	cp := make(map[string]ai.Usage, len(c.byModel))
	maps.Copy(cp, c.byModel)
	return c.total, cp
}

func withRunUsageCollector(ctx context.Context, c *runUsageCollector) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, runUsageCtxKey{}, c)
}

func runUsageCollectorFromContext(ctx context.Context) *runUsageCollector {
	if ctx == nil {
		return nil
	}
	c, _ := ctx.Value(runUsageCtxKey{}).(*runUsageCollector)
	return c
}

func isZeroUsage(u ai.Usage) bool {
	return u.PromptTokens == 0 &&
		u.CompletionTokens == 0 &&
		u.TotalTokens == 0 &&
		u.CacheCreationInputTokens == 0 &&
		u.CacheReadInputTokens == 0 &&
		u.ReasoningTokens == 0
}

// UsageSnapshot 返回当前 Agent 上下文占用与累计 Token 用量的并发安全快照。
func (a *Agent) UsageSnapshot() UsageSnapshot {
	a.usageMu.RLock()
	defer a.usageMu.RUnlock()
	var byModel map[string]ai.Usage
	if len(a.usageByModel) > 0 {
		byModel = make(map[string]ai.Usage, len(a.usageByModel))
		maps.Copy(byModel, a.usageByModel)
	}
	return UsageSnapshot{
		ModelContextSize:         a.ModelContextSize,
		ContextUsage:             a.ContextUsage,
		ContextUsageRatio:        a.ContextUsageRatio,
		ContextRemaining:         a.ContextRemaining,
		TotalInputTokens:         a.TotalInputTokens,
		TotalOutputTokens:        a.TotalOutputTokens,
		TotalCacheCreationTokens: a.TotalCacheCreationTokens,
		TotalCacheReadTokens:     a.TotalCacheReadTokens,
		TotalReasoningTokens:     a.TotalReasoningTokens,
		ByModel:                  byModel,
	}
}

func (a *Agent) addTotalsLocked(model string, u ai.Usage) {
	u = u.Normalized()
	a.TotalInputTokens += u.PromptTokens
	a.TotalOutputTokens += u.CompletionTokens
	a.TotalCacheCreationTokens += u.CacheCreationInputTokens
	a.TotalCacheReadTokens += u.CacheReadInputTokens
	a.TotalReasoningTokens += u.ReasoningTokens
	if !isZeroUsage(u) {
		if model == "" {
			model = a.Config.Model
		}
		if a.usageByModel == nil {
			a.usageByModel = map[string]ai.Usage{}
		}
		a.usageByModel[model] = a.usageByModel[model].Add(u)
	}
}

func (a *Agent) updateContextUsageLocked(tokens int64) {
	if tokens < 0 {
		tokens = 0
	}
	a.ContextUsage = tokens
	if a.ModelContextSize > 0 {
		a.ContextUsageRatio = float64(a.ContextUsage) / float64(a.ModelContextSize)
		a.ContextRemaining = max(a.ModelContextSize-a.ContextUsage, 0)
	} else {
		a.ContextUsageRatio = 0
		a.ContextRemaining = 0
	}
}

func (a *Agent) resetContextUsage() {
	a.usageMu.Lock()
	a.ContextUsage = 0
	a.ContextUsageRatio = 0
	a.ContextRemaining = 0
	a.usageMu.Unlock()
}

func (a *Agent) setEstimatedContextUsage(estimatedTokens int64) {
	a.usageMu.Lock()
	a.updateContextUsageLocked(estimatedTokens)
	a.usageMu.Unlock()
}

func (a *Agent) applyUsage(u ai.Usage) {
	a.applyUsageCtx(context.Background(), u)
}

func (a *Agent) applyUsageCtx(ctx context.Context, u ai.Usage) {
	u = u.Normalized()
	model := a.Config.Model
	a.usageMu.Lock()
	a.addTotalsLocked(model, u)
	// 仅在 Provider 返回有效 PromptTokens 时刷新上下文占用，避免无 usage 流（如 DisableStreamUsage）将其覆盖归零。
	if u.PromptTokens > 0 {
		a.updateContextUsageLocked(u.PromptTokens)
	}
	a.usageMu.Unlock()
	if c := runUsageCollectorFromContext(ctx); c != nil {
		c.add(model, u)
	}
}

// addSideUsage 记录辅助调用（如压缩、记忆提取、Dream、SubAgent）的 Token 开销；
// 仅累加总量与按模型分桶，不覆盖主对话的 ContextUsage。
func (a *Agent) addSideUsage(model string, u ai.Usage) {
	a.addSideUsageCtx(context.Background(), model, u)
}

func (a *Agent) addSideUsageCtx(ctx context.Context, model string, u ai.Usage) {
	if isZeroUsage(u) {
		return
	}
	u = u.Normalized()
	if model == "" {
		model = a.Config.Model
	}
	a.usageMu.Lock()
	a.addTotalsLocked(model, u)
	a.usageMu.Unlock()
	if c := runUsageCollectorFromContext(ctx); c != nil {
		c.add(model, u)
	}
}

func (a *Agent) addSideUsageMapCtx(ctx context.Context, byModel map[string]ai.Usage) {
	for model, u := range byModel {
		a.addSideUsageCtx(ctx, model, u)
	}
}

// Post 非流式调用底层 [ai.Provider.Generate]。
func (a *Agent) Post(ctx context.Context, msgs *[]ai.ModelMessage) (*ai.GenOut, error) {
	out, err := a.provider.Generate(ctx, a.genRequest(msgs))
	if err != nil {
		return nil, err
	}
	a.applyUsageCtx(ctx, out.Usage)
	return out, nil
}

// PostStreaming 使用 [ai.Provider.Stream]；在收到文本增量时回调 onTextDelta，返回聚合后的 [ai.GenOut]（与非流式语义一致，便于处理 tool_calls）。
func (a *Agent) PostStreaming(
	ctx context.Context,
	msgs *[]ai.ModelMessage,
	onTextDelta func(delta string),
) (*ai.GenOut, error) {
	return a.postStreaming(ctx, msgs, onTextDelta, nil)
}

func (a *Agent) postStreaming(
	ctx context.Context,
	msgs *[]ai.ModelMessage,
	onTextDelta func(delta string),
	onThinkingDelta func(delta string),
) (*ai.GenOut, error) {
	reader, err := a.provider.Stream(ctx, a.genRequest(msgs))
	if err != nil {
		return nil, err
	}
	defer reader.Close()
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
		case ai.StreamKindThinkingDelta:
			if onThinkingDelta != nil && ev.Thinking != "" {
				onThinkingDelta(ev.Thinking)
			}
		case ai.StreamKindFinish:
			if ev.Finish != nil {
				if ev.Finish.Out != nil {
					final = ev.Finish.Out
				}
				a.applyUsageCtx(ctx, ev.Finish.Usage)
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

// ToolDefs 返回当前注册工具的快照（名称、说明、参数 schema），供 UI 等展示用。
func (a *Agent) ToolDefs() []ai.ToolDef {
	if len(a.toolDefs) == 0 {
		return nil
	}
	return append([]ai.ToolDef(nil), a.toolDefs...)
}

func (a *Agent) SetCompactor(c Compactor) {
	a.Compactor = c
}

func (a *Agent) ExecTool(ctx context.Context, id string, name string, msg json.RawMessage, onData func(data string)) ai.ToolResultPart {
	name = ai.SanitizeToolName(name)
	tdef, ok := a.toolMap[name]
	Logger.Debug("exec tool", "agent", a.Name, "id", id, "tool", name, "found", ok)
	if !ok {
		return ai.ToolResultPart{ToolCallID: id, Content: fmt.Sprintf("Tool not found: %s", name), IsError: true}
	}
	if tdef.Function == nil {
		return ai.ToolResultPart{ToolCallID: id, Content: fmt.Sprintf("Tool has no function: %s", name), IsError: true}
	}
	s, err := tdef.Function(ctx, msg, onData)
	if err != nil {
		return ai.ToolResultPart{ToolCallID: id, Content: err.Error(), IsError: true}
	}
	return ai.ToolResultPart{ToolCallID: id, Content: s, IsError: false}
}

// AddSubAgent 注册命名子 Agent，供 [Agent.TaskToolDef] 与 [Agent.GetSubAgentDescriptions] 使用。
func (a *Agent) AddSubAgent(name string, sub *Agent) {
	name = strings.TrimSpace(name)
	if name == "" || sub == nil {
		return
	}
	if a.SubAgents == nil {
		a.SubAgents = map[string]*Agent{}
	}
	a.SubAgents[name] = sub
}

func (a *Agent) GetSubAgentDescriptions() string {
	if len(a.SubAgents) == 0 {
		return ""
	}
	names := slices.Collect(maps.Keys(a.SubAgents))
	slices.Sort(names)
	lines := make([]string, 0, len(names))
	for _, name := range names {
		sub := a.SubAgents[name]
		desc := sub.Name
		if desc == "" {
			desc = name
		}
		if sub.Config.Model != "" {
			desc = fmt.Sprintf("%s (model=%s)", desc, sub.Config.Model)
		}
		lines = append(lines, fmt.Sprintf("- %s: %s", name, desc))
	}
	return strings.Join(lines, "\n")
}

// TaskToolDef 返回绑定当前 Agent.SubAgents 的 task 工具，允许主 Agent 委派子任务并透传 ctx。
func (a *Agent) TaskToolDef() tools.Tool {
	return tools.GenerateTaskToolDefWithRunner(a.GetSubAgentDescriptions(), func(ctx context.Context, in tools.TaskInput, onData func(string)) (string, error) {
		sub, ok := a.SubAgents[in.AgentName]
		if !ok || sub == nil {
			available := slices.Collect(maps.Keys(a.SubAgents))
			slices.Sort(available)
			return "", fmt.Errorf("subagent %q not found (available: %s)", in.AgentName, strings.Join(available, ", "))
		}
		var subHistory []ai.ModelMessage
		userIn := ai.UserText(in.Prompt)
		res, err := sub.RunLoop(ctx, LoopOptions{
			ResetHistory: true,
			Input:        &userIn,
			History:      &subHistory,
			OnTextDelta: func(delta string) {
				if onData != nil {
					onData(delta)
				}
			},
		})
		if res != nil {
			a.addSideUsageMapCtx(ctx, res.UsageByModel)
		}
		if err != nil {
			return "", err
		}
		return res.Text, nil
	})
}

// WaitMemory 等待当前所有后台异步记忆提取与 Dream 任务完成（适用于进程优雅退出或测试）。
func (a *Agent) WaitMemory() {
	a.memoryWG.Wait()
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

func (a *Agent) RunLoop(ctx context.Context, opts LoopOptions) (result *LoopResult, runErr error) {
	const defaultMaxTurns = 32

	history := &a.history
	if opts.History != nil {
		history = opts.History
	}

	if opts.ResetHistory {
		*history = []ai.ModelMessage{}
		a.resetContextUsage()
		a.memoryCursorMu.Lock()
		a.lastExtractedMsgCount = 0
		a.memoryCursorMu.Unlock()
		if dc, ok := a.Compactor.(*DefaultCompactor); ok {
			dc.Reset()
		}
	}
	// InjectSplit: prepend MEMORY.md index once as the first user message (Claude Code user-context path).
	if a.memoryInjectMode == memory.InjectSplit && a.memoryUserIndex != "" && len(*history) == 0 {
		*history = append(*history, ai.UserText(a.memoryUserIndex))
	}
	if opts.Input != nil {
		*history = append(*history, *opts.Input)
	}

	maxTurns := opts.MaxTurns
	if maxTurns <= 0 {
		maxTurns = defaultMaxTurns
	}

	result = &LoopResult{}
	runCollector := &runUsageCollector{}
	runCtx := withRunUsageCollector(ctx, runCollector)
	defer func() {
		result.Usage, result.UsageByModel = runCollector.snapshot()
	}()
	defer func() {
		if runErr != nil || ctx.Err() != nil {
			return
		}
		if strings.TrimSpace(a.memoryWorkdir) == "" || !memory.MemoryEnabled() {
			return
		}
		snapshot := append([]ai.ModelMessage(nil), (*history)...)
		runMemoryPost := func(mctx context.Context) {
			a.memoryRunMu.Lock()
			defer a.memoryRunMu.Unlock()
			if err := a.maybeExtractSessionMemory(mctx, &snapshot); err != nil {
				Logger.Debug("memory auto-extract failed", "agent", a.Name, "err", err)
			}
			if err := a.maybeAutoDream(mctx); err != nil {
				Logger.Debug("memory auto-dream failed", "agent", a.Name, "err", err)
			}
		}
		if a.AsyncMemory {
			timeout := a.MemoryAsyncTimeout
			if timeout <= 0 {
				timeout = 90 * time.Second
			}
			a.memoryWG.Add(1)
			go func() {
				defer a.memoryWG.Done()
				mctx, cancel := context.WithTimeout(context.Background(), timeout)
				defer cancel()
				runMemoryPost(mctx)
			}()
			return
		}
		runMemoryPost(ctx)
	}()
	for turn := 0; turn < maxTurns; turn++ {
		if a.Compactor != nil {
			if err := a.Compactor.BeforeModelCall(runCtx, a, history); err != nil {
				return result, err
			}
		}
		resp, err := a.postStreaming(runCtx, history, opts.OnTextDelta, opts.OnThinkingDelta)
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
		hitToolLimit := false
		if resp.Message != nil {
			for _, p := range resp.Message.Parts {
				call, ok := p.(ai.ToolCallPart)
				if !ok {
					continue
				}
				if opts.MaxToolCalls > 0 && result.ToolCalls >= opts.MaxToolCalls {
					hitToolLimit = true
					result.HitToolLimit = true
					tr := ai.ToolResultPart{
						ToolCallID: call.ID,
						Content:    "tool call limit reached",
						IsError:    true,
					}
					toolParts = append(toolParts, tr)
					continue
				}
				toolName := ai.SanitizeToolName(call.Name)
				if opts.OnToolCall != nil {
					opts.OnToolCall(toolName, call.Arguments)
				}

				tr := a.ExecTool(runCtx, call.ID, toolName, call.Arguments, func(data string) {
					if opts.OnToolData != nil {
						opts.OnToolData(toolName, data)
					}
				})
				if a.Compactor != nil {
					tr = a.Compactor.CompactToolResult(a, tr)
				}
				result.ToolCalls++

				if opts.MaxToolResultChars > 0 {
					tr.Content = ai.TruncateRunes(tr.Content, opts.MaxToolResultChars)
				}
				if tr.IsError && opts.OnToolError != nil {
					opts.OnToolError(toolName, tr.Content)
				}
				if opts.OnToolDone != nil {
					opts.OnToolDone(toolName, tr.Content, tr.IsError)
				}
				toolParts = append(toolParts, tr)
			}
		}

		if len(toolParts) == 0 {
			return result, fmt.Errorf("agents: finish_reason=tool_calls but no tool call parts found")
		}
		*history = append(*history, ai.ModelMessage{Role: ai.RoleTool, Parts: toolParts})
		if hitToolLimit {
			return result, nil
		}
	}

	result.HitTurnLimit = true
	return result, nil
}
