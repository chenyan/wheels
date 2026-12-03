package ai

import (
	"context"
	"encoding/json"
	"errors"
)

// ErrUnsupported 表示当前 Provider 未实现该能力（例如某厂商暂无独立图像生成接口）。
var ErrUnsupported = errors.New("ai: provider does not support this operation")

// --- 角色 ---

type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

// --- 消息内容块（对齐 AI SDK message parts）---

type ContentPart interface {
	isPart()
}

type TextPart struct {
	Text string
}

func (TextPart) isPart() {}

type ImagePart struct {
	URL    string
	Detail string // OpenAI: low | high | auto
}

func (ImagePart) isPart() {}

type ToolCallPart struct {
	ID        string
	Name      string
	Arguments json.RawMessage
}

func (ToolCallPart) isPart() {}

type ToolResultPart struct {
	ToolCallID string
	Content    string
	IsError    bool
}

func (ToolResultPart) isPart() {}

// ThinkingPart 表示模型的内部思考/推理块（如 Claude Extended Thinking / Redacted Thinking）。
// Signature 在 Anthropic 多轮工具调用回传历史时必须原样保留。
type ThinkingPart struct {
	Thinking  string
	Signature string
	Redacted  bool
}

func (ThinkingPart) isPart() {}

// ModelMessage 单条对话消息；纯文本可只放 [TextPart]。
type ModelMessage struct {
	Role         Role
	Name         string
	Parts        []ContentPart
	CacheControl string // 可选 Prompt Cache 断点标记，例如 "ephemeral"
}

// UserText 构造仅含一段文本的 user 消息。
func UserText(text string) ModelMessage {
	return ModelMessage{Role: RoleUser, Parts: []ContentPart{TextPart{Text: text}}}
}

// --- 生成请求 Gen / 响应 GenOut ---

type ToolDef struct {
	Name        string
	Description string
	Parameters  json.RawMessage // JSON Schema object
}

type ToolChoiceKind int

const (
	ToolChoiceAuto ToolChoiceKind = iota
	ToolChoiceNone
	ToolChoiceRequired
	ToolChoiceFunction
)

// ToolChoice 控制模型如何使用工具。
type ToolChoice struct {
	Kind ToolChoiceKind
	Func string // 当 Kind 为 ToolChoiceFunction 时为必填
}

type Gen struct {
	Model           string
	System          string
	Messages        []ModelMessage
	Prompt          string // 与 Messages 互斥补位：非空且 Messages 为空时视为单条 user 文本
	MaxTokens       *int64
	Temperature     *float64
	TopP            *float64
	StopSequences   []string
	Tools           []ToolDef
	ToolChoice      ToolChoice
	CacheSystem     bool   // 为 true 时在支持 Prompt Caching 的 Provider（如 Anthropic）上缓存 System 块
	CacheTools      bool   // 为 true 时在支持 Prompt Caching 的 Provider 上缓存工具定义尾部断点
	ThinkingBudget  *int64 // 非空且 >0 时启用扩展思考预算（如 Anthropic extended thinking）
	ReasoningEffort string // 推理强度（如 OpenAI "low" | "medium" | "high"）
}

type FinishReason string

const (
	FinishStop          FinishReason = "stop"
	FinishLength        FinishReason = "length"
	FinishToolCalls     FinishReason = "tool_calls"
	FinishContentFilter FinishReason = "content_filter"
	FinishEndTurn       FinishReason = "end_turn"
	FinishUnknown       FinishReason = "unknown"
)

// Usage 记录单次模型调用的归一化 Token 用量（跨 Provider 统一口径）：
//   - PromptTokens 为总输入 Token，已包含 CacheCreationInputTokens 与 CacheReadInputTokens；
//     未命中缓存的普通输入 Token 为 UncachedInputTokens() = max(PromptTokens - CacheCreationInputTokens - CacheReadInputTokens, 0)。
//   - CompletionTokens 为总输出 Token，已包含 ReasoningTokens。
//   - TotalTokens 为总 Token（通常等于 PromptTokens + CompletionTokens）。
type Usage struct {
	PromptTokens             int64
	CompletionTokens         int64
	TotalTokens              int64
	CacheCreationInputTokens int64
	CacheReadInputTokens     int64
	ReasoningTokens          int64
}

// Normalized 返回补齐 TotalTokens 后的副本（当 TotalTokens==0 时自动补为 PromptTokens+CompletionTokens）。
func (u Usage) Normalized() Usage {
	if u.TotalTokens == 0 && (u.PromptTokens != 0 || u.CompletionTokens != 0) {
		u.TotalTokens = u.PromptTokens + u.CompletionTokens
	}
	return u
}

// UncachedInputTokens 返回扣除缓存写入与缓存读取后的常规计费输入 Token 数（下限 0）。
func (u Usage) UncachedInputTokens() int64 {
	v := u.PromptTokens - u.CacheCreationInputTokens - u.CacheReadInputTokens
	if v < 0 {
		return 0
	}
	return v
}

// Add 将另一份 Usage 累加到当前 Usage 并返回新值。
func (u Usage) Add(other Usage) Usage {
	a := u.Normalized()
	b := other.Normalized()
	return Usage{
		PromptTokens:             a.PromptTokens + b.PromptTokens,
		CompletionTokens:         a.CompletionTokens + b.CompletionTokens,
		TotalTokens:              a.TotalTokens + b.TotalTokens,
		CacheCreationInputTokens: a.CacheCreationInputTokens + b.CacheCreationInputTokens,
		CacheReadInputTokens:     a.CacheReadInputTokens + b.CacheReadInputTokens,
		ReasoningTokens:          a.ReasoningTokens + b.ReasoningTokens,
	}
}

type GenOut struct {
	Text         string
	Message      *ModelMessage
	FinishReason FinishReason
	Usage        Usage
	Raw          any
}

// --- 图像 Img / ImgOut ---

type Img struct {
	Model          string
	Prompt         string
	N              int
	Size           string
	Quality        string
	ResponseFormat string // url | b64_json
}

type ImageOutput struct {
	URL     string
	B64JSON string
	MIME    string
}

type ImgOut struct {
	Images []ImageOutput
	Usage  *Usage
}

// --- 流式 ---

type StreamKind int

const (
	StreamKindTextDelta StreamKind = iota
	StreamKindThinkingDelta
	StreamKindToolCallStart
	StreamKindToolCallDelta
	StreamKindToolCallEnd
	StreamKindFinish
	StreamKindError
)

type StreamFinish struct {
	Reason FinishReason
	Usage  Usage
	// Out 流正常结束时的完整生成结果（含 Message 中的 tool_calls）；部分错误路径可能为 nil。
	Out *GenOut
}

// StreamEvent 流式增量事件。
type StreamEvent struct {
	Kind StreamKind

	Text          string // StreamKindTextDelta
	Thinking      string // StreamKindThinkingDelta
	ToolCallID    string // tool 相关
	ToolName      string
	ToolArgsDelta string        // StreamKindToolCallDelta：参数 JSON 片段
	Finish        *StreamFinish // StreamKindFinish
	Err           error         // StreamKindError
}

// StreamReader 拉取流式事件；在收到 StreamKindFinish 之后再次调用应返回 io.EOF。
// 调用方结束读取或提前中止时应调用 Close 释放底层连接资源。
type StreamReader interface {
	Next(ctx context.Context) (StreamEvent, error)
	Close() error
}
