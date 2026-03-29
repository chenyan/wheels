package anthropic

import (
	"encoding/json"
	"fmt"
	"strings"

	claude "github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/packages/param"
	"github.com/anthropics/anthropic-sdk-go/shared/constant"

	"github.com/chenyan/wheels/ai"
)

const defaultMaxTokens int64 = 4096

func toolDefsToAnthropic(tools []ai.ToolDef) ([]claude.ToolUnionParam, error) {
	out := make([]claude.ToolUnionParam, 0, len(tools))
	for _, t := range tools {
		tp, err := toolDefToAnthropic(t)
		if err != nil {
			return nil, err
		}
		out = append(out, tp)
	}
	return out, nil
}

func toolDefToAnthropic(t ai.ToolDef) (claude.ToolUnionParam, error) {
	var schema claude.ToolInputSchemaParam
	if len(t.Parameters) > 0 {
		if err := json.Unmarshal(t.Parameters, &schema); err != nil {
			return claude.ToolUnionParam{}, fmt.Errorf("tool %q parameters: %w", t.Name, err)
		}
	} else {
		schema.Type = "object"
	}
	return claude.ToolUnionParam{OfTool: &claude.ToolParam{
		Name:        t.Name,
		Description: claude.String(t.Description),
		InputSchema: schema,
	}}, nil
}

func toolChoiceToAnthropic(tc ai.ToolChoice) claude.ToolChoiceUnionParam {
	switch tc.Kind {
	case ai.ToolChoiceNone:
		n := claude.NewToolChoiceNoneParam()
		return claude.ToolChoiceUnionParam{OfNone: &n}
	case ai.ToolChoiceRequired:
		a := claude.ToolChoiceAnyParam{Type: constant.Any("any")}
		return claude.ToolChoiceUnionParam{OfAny: &a}
	case ai.ToolChoiceFunction:
		if tc.Func != "" {
			return claude.ToolChoiceParamOfTool(tc.Func)
		}
		fallthrough
	default:
		a := claude.ToolChoiceAutoParam{Type: constant.Auto("auto")}
		return claude.ToolChoiceUnionParam{OfAuto: &a}
	}
}

func buildParams(req *ai.Gen, system string, msgs []ai.ModelMessage) (claude.MessageNewParams, error) {
	maxTok := defaultMaxTokens
	if req.MaxTokens != nil && *req.MaxTokens > 0 {
		maxTok = *req.MaxTokens
	}

	amsg, err := messagesToAnthropic(msgs)
	if err != nil {
		return claude.MessageNewParams{}, err
	}

	p := claude.MessageNewParams{
		Model:     claude.Model(req.Model),
		MaxTokens: maxTok,
		Messages:  amsg,
	}
	if system != "" {
		p.System = []claude.TextBlockParam{{Text: system}}
	}
	if len(req.StopSequences) > 0 {
		p.StopSequences = req.StopSequences
	}
	if req.Temperature != nil {
		p.Temperature = param.NewOpt(*req.Temperature)
	}
	if req.TopP != nil {
		p.TopP = param.NewOpt(*req.TopP)
	}
	if len(req.Tools) > 0 {
		tools, err := toolDefsToAnthropic(req.Tools)
		if err != nil {
			return claude.MessageNewParams{}, err
		}
		p.Tools = tools
		p.ToolChoice = toolChoiceToAnthropic(req.ToolChoice)
	}
	return p, nil
}

func messagesToAnthropic(msgs []ai.ModelMessage) ([]claude.MessageParam, error) {
	var out []claude.MessageParam
	i := 0
	for i < len(msgs) {
		m := msgs[i]
		switch m.Role {
		case ai.RoleUser:
			blocks, err := userPartsToBlocks(m.Parts)
			if err != nil {
				return nil, err
			}
			out = append(out, claude.NewUserMessage(blocks...))
			i++
		case ai.RoleAssistant:
			blocks, err := assistantPartsToBlocks(m.Parts)
			if err != nil {
				return nil, err
			}
			out = append(out, claude.NewAssistantMessage(blocks...))
			i++
		case ai.RoleTool:
			var blocks []claude.ContentBlockParamUnion
			for i < len(msgs) && msgs[i].Role == ai.RoleTool {
				tr, err := toolResultFromParts(msgs[i].Parts)
				if err != nil {
					return nil, err
				}
				blocks = append(blocks, claude.NewToolResultBlock(tr.ToolCallID, tr.Content, tr.IsError))
				i++
			}
			out = append(out, claude.NewUserMessage(blocks...))
		default:
			return nil, fmt.Errorf("anthropic: unsupported message role %q", m.Role)
		}
	}
	return out, nil
}

func toolResultFromParts(parts []ai.ContentPart) (ai.ToolResultPart, error) {
	for _, p := range parts {
		if tr, ok := p.(ai.ToolResultPart); ok {
			return tr, nil
		}
	}
	return ai.ToolResultPart{}, fmt.Errorf("anthropic: tool message has no ToolResultPart")
}

func userPartsToBlocks(parts []ai.ContentPart) ([]claude.ContentBlockParamUnion, error) {
	if len(parts) == 0 {
		return nil, fmt.Errorf("anthropic: empty user message")
	}
	var blocks []claude.ContentBlockParamUnion
	for _, p := range parts {
		switch v := p.(type) {
		case ai.TextPart:
			blocks = append(blocks, claude.NewTextBlock(v.Text))
		case ai.ImagePart:
			src := claude.URLImageSourceParam{
				Type: constant.URL("url"),
				URL:  v.URL,
			}
			blocks = append(blocks, claude.NewImageBlock(src))
		case ai.ToolResultPart:
			blocks = append(blocks, claude.NewToolResultBlock(v.ToolCallID, v.Content, v.IsError))
		default:
			return nil, fmt.Errorf("anthropic: unsupported user content part %T", p)
		}
	}
	return blocks, nil
}

func assistantPartsToBlocks(parts []ai.ContentPart) ([]claude.ContentBlockParamUnion, error) {
	var blocks []claude.ContentBlockParamUnion
	for _, p := range parts {
		switch v := p.(type) {
		case ai.TextPart:
			blocks = append(blocks, claude.NewTextBlock(v.Text))
		case ai.ToolCallPart:
			var input any
			if len(v.Arguments) > 0 {
				input = v.Arguments
			} else {
				input = json.RawMessage(`{}`)
			}
			blocks = append(blocks, claude.NewToolUseBlock(v.ID, input, v.Name))
		default:
			return nil, fmt.Errorf("anthropic: unsupported assistant content part %T", p)
		}
	}
	if len(blocks) == 0 {
		return nil, fmt.Errorf("anthropic: empty assistant message")
	}
	return blocks, nil
}

func messageToGenOut(msg *claude.Message) *ai.GenOut {
	if msg == nil {
		return nil
	}
	parts := make([]ai.ContentPart, 0, len(msg.Content))
	var textConcat strings.Builder
	for _, cb := range msg.Content {
		switch v := cb.AsAny().(type) {
		case claude.TextBlock:
			parts = append(parts, ai.TextPart{Text: v.Text})
			textConcat.WriteString(v.Text)
		case claude.ToolUseBlock:
			parts = append(parts, ai.ToolCallPart{
				ID:        v.ID,
				Name:      v.Name,
				Arguments: v.Input,
			})
		default:
			continue
		}
	}
	mm := &ai.ModelMessage{Role: ai.RoleAssistant, Parts: parts}
	return &ai.GenOut{
		Text:         textConcat.String(),
		Message:      mm,
		FinishReason: stopReasonToFinish(msg.StopReason),
		Usage: ai.Usage{
			PromptTokens:     msg.Usage.InputTokens,
			CompletionTokens: msg.Usage.OutputTokens,
			TotalTokens:      msg.Usage.InputTokens + msg.Usage.OutputTokens,
		},
		Raw: msg,
	}
}

func stopReasonToFinish(r claude.StopReason) ai.FinishReason {
	switch r {
	case claude.StopReasonEndTurn:
		return ai.FinishEndTurn
	case claude.StopReasonMaxTokens:
		return ai.FinishLength
	case claude.StopReasonToolUse:
		return ai.FinishToolCalls
	case claude.StopReasonStopSequence:
		return ai.FinishStop
	default:
		if r == "" {
			return ai.FinishUnknown
		}
		return ai.FinishReason(r)
	}
}
