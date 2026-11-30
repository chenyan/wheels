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

func buildParams(req *ai.Gen, system string, msgs []ai.ModelMessage, fallbackMaxTokens int64) (claude.MessageNewParams, error) {
	maxTok := fallbackMaxTokens
	if maxTok <= 0 {
		maxTok = defaultMaxTokens
	}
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
		sb := claude.TextBlockParam{Text: system}
		if req.CacheSystem {
			sb.CacheControl = claude.NewCacheControlEphemeralParam()
		}
		p.System = []claude.TextBlockParam{sb}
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
	if req.ThinkingBudget != nil && *req.ThinkingBudget > 0 {
		p.Thinking = claude.ThinkingConfigParamOfEnabled(*req.ThinkingBudget)
	}
	if len(req.Tools) > 0 {
		tools, err := toolDefsToAnthropic(req.Tools)
		if err != nil {
			return claude.MessageNewParams{}, err
		}
		if req.CacheTools && len(tools) > 0 && tools[len(tools)-1].OfTool != nil {
			tools[len(tools)-1].OfTool.CacheControl = claude.NewCacheControlEphemeralParam()
		}
		p.Tools = tools
		p.ToolChoice = toolChoiceToAnthropic(req.ToolChoice)
	}
	return p, nil
}

func appendMergedMessage(out *[]claude.MessageParam, role claude.MessageParamRole, blocks []claude.ContentBlockParamUnion) {
	if len(blocks) == 0 {
		return
	}
	if n := len(*out); n > 0 && (*out)[n-1].Role == role {
		(*out)[n-1].Content = append((*out)[n-1].Content, blocks...)
		return
	}
	*out = append(*out, claude.MessageParam{
		Role:    role,
		Content: blocks,
	})
}

func applyBlockCacheControl(blocks []claude.ContentBlockParamUnion, cacheControl string) {
	if strings.ToLower(strings.TrimSpace(cacheControl)) != "ephemeral" || len(blocks) == 0 {
		return
	}
	last := &blocks[len(blocks)-1]
	cc := claude.NewCacheControlEphemeralParam()
	switch {
	case last.OfText != nil:
		last.OfText.CacheControl = cc
	case last.OfToolResult != nil:
		last.OfToolResult.CacheControl = cc
	case last.OfImage != nil:
		last.OfImage.CacheControl = cc
	case last.OfToolUse != nil:
		last.OfToolUse.CacheControl = cc
	}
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
			applyBlockCacheControl(blocks, m.CacheControl)
			appendMergedMessage(&out, claude.MessageParamRoleUser, blocks)
			i++
		case ai.RoleAssistant:
			blocks, err := assistantPartsToBlocks(m.Parts)
			if err != nil {
				return nil, err
			}
			applyBlockCacheControl(blocks, m.CacheControl)
			appendMergedMessage(&out, claude.MessageParamRoleAssistant, blocks)
			i++
		case ai.RoleTool:
			var blocks []claude.ContentBlockParamUnion
			var lastCache string
			for i < len(msgs) && msgs[i].Role == ai.RoleTool {
				trs, err := toolResultsFromParts(msgs[i].Parts)
				if err != nil {
					return nil, err
				}
				for _, tr := range trs {
					blocks = append(blocks, claude.NewToolResultBlock(tr.ToolCallID, tr.Content, tr.IsError))
				}
				if msgs[i].CacheControl != "" {
					lastCache = msgs[i].CacheControl
				}
				i++
			}
			applyBlockCacheControl(blocks, lastCache)
			appendMergedMessage(&out, claude.MessageParamRoleUser, blocks)
		default:
			return nil, fmt.Errorf("anthropic: unsupported message role %q", m.Role)
		}
	}
	return out, nil
}

func toolResultsFromParts(parts []ai.ContentPart) ([]ai.ToolResultPart, error) {
	var out []ai.ToolResultPart
	for _, p := range parts {
		if tr, ok := p.(ai.ToolResultPart); ok {
			out = append(out, tr)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("anthropic: tool message has no ToolResultPart")
	}
	return out, nil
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
			blk, err := imagePartToBlock(v)
			if err != nil {
				return nil, err
			}
			blocks = append(blocks, blk)
		case ai.ToolResultPart:
			blocks = append(blocks, claude.NewToolResultBlock(v.ToolCallID, v.Content, v.IsError))
		default:
			return nil, fmt.Errorf("anthropic: unsupported user content part %T", p)
		}
	}
	return blocks, nil
}

func imagePartToBlock(v ai.ImagePart) (claude.ContentBlockParamUnion, error) {
	raw := strings.TrimSpace(v.URL)
	if strings.HasPrefix(raw, "data:") {
		meta, payload, ok := strings.Cut(raw[len("data:"):], ",")
		if !ok || !strings.HasSuffix(strings.ToLower(meta), ";base64") {
			return claude.ContentBlockParamUnion{}, fmt.Errorf("anthropic: unsupported data URL image format")
		}
		mediaType := strings.TrimSpace(meta[:len(meta)-len(";base64")])
		if mediaType == "" || payload == "" {
			return claude.ContentBlockParamUnion{}, fmt.Errorf("anthropic: invalid base64 image data URL")
		}
		src := claude.Base64ImageSourceParam{
			Type:      constant.Base64("base64"),
			MediaType: claude.Base64ImageSourceMediaType(mediaType),
			Data:      payload,
		}
		return claude.NewImageBlock(src), nil
	}
	src := claude.URLImageSourceParam{
		Type: constant.URL("url"),
		URL:  raw,
	}
	return claude.NewImageBlock(src), nil
}

func assistantPartsToBlocks(parts []ai.ContentPart) ([]claude.ContentBlockParamUnion, error) {
	var blocks []claude.ContentBlockParamUnion
	for _, p := range parts {
		switch v := p.(type) {
		case ai.TextPart:
			blocks = append(blocks, claude.NewTextBlock(v.Text))
		case ai.ThinkingPart:
			if v.Redacted {
				blocks = append(blocks, claude.NewRedactedThinkingBlock(v.Signature))
			} else {
				blocks = append(blocks, claude.NewThinkingBlock(v.Signature, v.Thinking))
			}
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
		case claude.ThinkingBlock:
			parts = append(parts, ai.ThinkingPart{
				Thinking:  v.Thinking,
				Signature: v.Signature,
			})
		case claude.RedactedThinkingBlock:
			parts = append(parts, ai.ThinkingPart{
				Signature: v.Data,
				Redacted:  true,
			})
		case claude.ToolUseBlock:
			parts = append(parts, ai.ToolCallPart{
				ID:        v.ID,
				Name:      ai.SanitizeToolName(v.Name),
				Arguments: v.Input,
			})
		default:
			continue
		}
	}
	totalInput := msg.Usage.InputTokens + msg.Usage.CacheCreationInputTokens + msg.Usage.CacheReadInputTokens
	mm := &ai.ModelMessage{Role: ai.RoleAssistant, Parts: parts}
	return &ai.GenOut{
		Text:         textConcat.String(),
		Message:      mm,
		FinishReason: stopReasonToFinish(msg.StopReason),
		Usage: ai.Usage{
			PromptTokens:             totalInput,
			CompletionTokens:         msg.Usage.OutputTokens,
			TotalTokens:              totalInput + msg.Usage.OutputTokens,
			CacheCreationInputTokens: msg.Usage.CacheCreationInputTokens,
			CacheReadInputTokens:     msg.Usage.CacheReadInputTokens,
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
