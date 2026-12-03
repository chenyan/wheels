package openai

import (
	"encoding/json"
	"fmt"
	"strings"

	oai "github.com/openai/openai-go"
	"github.com/openai/openai-go/packages/param"
	"github.com/openai/openai-go/shared"
	"github.com/openai/openai-go/shared/constant"

	"github.com/chenyan/wheels/ai"
)

func toolDefsToOpenAI(tools []ai.ToolDef) ([]oai.ChatCompletionToolParam, error) {
	out := make([]oai.ChatCompletionToolParam, 0, len(tools))
	for _, t := range tools {
		tp, err := toolDefToOpenAI(t)
		if err != nil {
			return nil, err
		}
		out = append(out, tp)
	}
	return out, nil
}

func toolDefToOpenAI(t ai.ToolDef) (oai.ChatCompletionToolParam, error) {
	fn := shared.FunctionDefinitionParam{
		Name: t.Name,
	}
	if t.Description != "" {
		fn.Description = param.NewOpt(t.Description)
	}
	if len(t.Parameters) > 0 {
		var m map[string]any
		if err := json.Unmarshal(t.Parameters, &m); err != nil {
			return oai.ChatCompletionToolParam{}, fmt.Errorf("tool %q parameters: %w", t.Name, err)
		}
		fn.Parameters = m
	}
	return oai.ChatCompletionToolParam{
		Type:     constant.Function("function"),
		Function: fn,
	}, nil
}

func toolChoiceToOpenAI(tc ai.ToolChoice) oai.ChatCompletionToolChoiceOptionUnionParam {
	switch tc.Kind {
	case ai.ToolChoiceNone:
		return oai.ChatCompletionToolChoiceOptionUnionParam{
			OfAuto: param.NewOpt(string(oai.ChatCompletionToolChoiceOptionAutoNone)),
		}
	case ai.ToolChoiceRequired:
		return oai.ChatCompletionToolChoiceOptionUnionParam{
			OfAuto: param.NewOpt(string(oai.ChatCompletionToolChoiceOptionAutoRequired)),
		}
	case ai.ToolChoiceFunction:
		if tc.Func != "" {
			return oai.ChatCompletionToolChoiceOptionParamOfChatCompletionNamedToolChoice(
				oai.ChatCompletionNamedToolChoiceFunctionParam{Name: tc.Func},
			)
		}
		fallthrough
	default:
		return oai.ChatCompletionToolChoiceOptionUnionParam{
			OfAuto: param.NewOpt(string(oai.ChatCompletionToolChoiceOptionAutoAuto)),
		}
	}
}

func buildChatParams(req *ai.Gen, system string, msgs []ai.ModelMessage) (oai.ChatCompletionNewParams, error) {
	omsgs, err := messagesToOpenAI(msgs)
	if err != nil {
		return oai.ChatCompletionNewParams{}, err
	}
	if system != "" {
		omsgs = append([]oai.ChatCompletionMessageParamUnion{oai.SystemMessage(system)}, omsgs...)
	}

	p := oai.ChatCompletionNewParams{
		Model:    shared.ChatModel(req.Model),
		Messages: omsgs,
	}
	if req.MaxTokens != nil && *req.MaxTokens > 0 {
		p.MaxCompletionTokens = param.NewOpt(*req.MaxTokens)
	}
	if req.Temperature != nil {
		p.Temperature = param.NewOpt(*req.Temperature)
	}
	if req.TopP != nil {
		p.TopP = param.NewOpt(*req.TopP)
	}
	if strings.TrimSpace(req.ReasoningEffort) != "" {
		p.ReasoningEffort = shared.ReasoningEffort(strings.TrimSpace(req.ReasoningEffort))
	}
	if len(req.StopSequences) == 1 {
		p.Stop = oai.ChatCompletionNewParamsStopUnion{OfString: param.NewOpt(req.StopSequences[0])}
	} else if len(req.StopSequences) > 1 {
		p.Stop = oai.ChatCompletionNewParamsStopUnion{OfStringArray: req.StopSequences}
	}
	if len(req.Tools) > 0 {
		tools, err := toolDefsToOpenAI(req.Tools)
		if err != nil {
			return oai.ChatCompletionNewParams{}, err
		}
		p.Tools = tools
		p.ToolChoice = toolChoiceToOpenAI(req.ToolChoice)
	}
	return p, nil
}

func messagesToOpenAI(msgs []ai.ModelMessage) ([]oai.ChatCompletionMessageParamUnion, error) {
	var out []oai.ChatCompletionMessageParamUnion
	for _, m := range msgs {
		switch m.Role {
		case ai.RoleUser:
			um, err := userMessageFromParts(m.Parts)
			if err != nil {
				return nil, err
			}
			out = append(out, um)
		case ai.RoleAssistant:
			am, err := assistantMessageFromParts(m.Parts)
			if err != nil {
				return nil, err
			}
			out = append(out, oai.ChatCompletionMessageParamUnion{OfAssistant: am})
		case ai.RoleTool:
			for _, p := range m.Parts {
				tr, ok := p.(ai.ToolResultPart)
				if !ok {
					continue
				}
				out = append(out, oai.ToolMessage(tr.Content, tr.ToolCallID))
			}
		default:
			return nil, fmt.Errorf("openai: unsupported role %q", m.Role)
		}
	}
	return out, nil
}

func userMessageFromParts(parts []ai.ContentPart) (oai.ChatCompletionMessageParamUnion, error) {
	if len(parts) == 0 {
		return oai.ChatCompletionMessageParamUnion{}, fmt.Errorf("openai: empty user message")
	}
	if len(parts) == 1 {
		if t, ok := parts[0].(ai.TextPart); ok {
			return oai.UserMessage(t.Text), nil
		}
	}
	var arr []oai.ChatCompletionContentPartUnionParam
	for _, p := range parts {
		switch v := p.(type) {
		case ai.TextPart:
			arr = append(arr, oai.TextContentPart(v.Text))
		case ai.ImagePart:
			img := oai.ChatCompletionContentPartImageImageURLParam{URL: v.URL}
			if v.Detail != "" {
				img.Detail = v.Detail
			}
			arr = append(arr, oai.ImageContentPart(img))
		case ai.ToolResultPart:
			return oai.ChatCompletionMessageParamUnion{}, fmt.Errorf("openai: ToolResultPart must use role tool, not user")
		default:
			return oai.ChatCompletionMessageParamUnion{}, fmt.Errorf("openai: unsupported user part %T", p)
		}
	}
	return oai.UserMessage(arr), nil
}

func assistantMessageFromParts(parts []ai.ContentPart) (*oai.ChatCompletionAssistantMessageParam, error) {
	var asst oai.ChatCompletionAssistantMessageParam
	asst.Role = constant.Assistant("assistant")
	var textBuf strings.Builder
	var calls []oai.ChatCompletionMessageToolCallParam
	for _, p := range parts {
		switch v := p.(type) {
		case ai.TextPart:
			textBuf.WriteString(v.Text)
		case ai.ThinkingPart:
			// OpenAI Chat Completions does not accept Anthropic thinking blocks in assistant history; ignore for cross-provider portability.
			continue
		case ai.ToolCallPart:
			args := strings.TrimSpace(string(v.Arguments))
			if args == "" {
				args = "{}"
			}
			calls = append(calls, oai.ChatCompletionMessageToolCallParam{
				ID:   v.ID,
				Type: constant.Function("function"),
				Function: oai.ChatCompletionMessageToolCallFunctionParam{
					Name:      v.Name,
					Arguments: args,
				},
			})
		default:
			return nil, fmt.Errorf("openai: unsupported assistant part %T", p)
		}
	}
	if textBuf.Len() > 0 {
		asst.Content.OfString = param.NewOpt(textBuf.String())
	}
	if len(calls) > 0 {
		asst.ToolCalls = calls
	}
	if textBuf.Len() == 0 && len(calls) == 0 {
		return nil, fmt.Errorf("openai: empty assistant message")
	}
	return &asst, nil
}

func completionToGenOut(chat *oai.ChatCompletion) *ai.GenOut {
	if chat == nil || len(chat.Choices) == 0 {
		return nil
	}
	ch := chat.Choices[0]
	msg := ch.Message
	var parts []ai.ContentPart
	if msg.Content != "" {
		parts = append(parts, ai.TextPart{Text: msg.Content})
	}
	for _, tc := range msg.ToolCalls {
		args := json.RawMessage(tc.Function.Arguments)
		parts = append(parts, ai.ToolCallPart{
			ID:        tc.ID,
			Name:      ai.SanitizeToolName(tc.Function.Name),
			Arguments: args,
		})
	}
	mm := &ai.ModelMessage{Role: ai.RoleAssistant, Parts: parts}
	text := msg.Content
	return &ai.GenOut{
		Text:         text,
		Message:      mm,
		FinishReason: finishReasonOpenAI(ch.FinishReason),
		Usage: ai.Usage{
			PromptTokens:         chat.Usage.PromptTokens,
			CompletionTokens:     chat.Usage.CompletionTokens,
			TotalTokens:          chat.Usage.TotalTokens,
			CacheReadInputTokens: chat.Usage.PromptTokensDetails.CachedTokens,
			ReasoningTokens:      chat.Usage.CompletionTokensDetails.ReasoningTokens,
		}.Normalized(),
		Raw: chat,
	}
}

func finishReasonOpenAI(fr string) ai.FinishReason {
	switch fr {
	case "stop":
		return ai.FinishStop
	case "length":
		return ai.FinishLength
	case "tool_calls":
		return ai.FinishToolCalls
	case "content_filter":
		return ai.FinishContentFilter
	default:
		if fr == "" {
			return ai.FinishUnknown
		}
		return ai.FinishReason(fr)
	}
}
