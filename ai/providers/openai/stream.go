package openai

import (
	"context"
	"io"
	"sort"

	"github.com/chenyan/wheels/ai"
	oai "github.com/openai/openai-go"
	"github.com/openai/openai-go/packages/param"
	"github.com/openai/openai-go/packages/ssestream"
)

// Stream 调用 Chat Completions 流式接口。
func (c *Client) Stream(ctx context.Context, req *ai.Gen) (ai.StreamReader, error) {
	system, msgs, err := ai.Prepare(req)
	if err != nil {
		return nil, err
	}
	params, err := buildChatParams(req, system, msgs)
	if err != nil {
		return nil, err
	}
	if !c.DisableStreamUsage {
		params.StreamOptions = oai.ChatCompletionStreamOptionsParam{
			IncludeUsage: param.NewOpt(true),
		}
	}
	stream := c.API.Chat.Completions.NewStreaming(ctx, params)
	return &streamReader{stream: stream}, nil
}

type streamReader struct {
	stream   *ssestream.Stream[oai.ChatCompletionChunk]
	acc      oai.ChatCompletionAccumulator
	pending  []ai.StreamEvent
	finished bool
	closed   bool

	sawFinishReason bool
	finishReason    ai.FinishReason
	finalUsage      ai.Usage
	hasUsage        bool

	toolStarted map[int]bool
	toolEnded   map[int]bool
	toolCallID  map[int]string
}

func (r *streamReader) Close() error {
	r.finished = true
	if r.closed {
		return nil
	}
	r.closed = true
	if r.stream != nil {
		return r.stream.Close()
	}
	return nil
}

func (r *streamReader) closeUnderlying() {
	if r.closed {
		return
	}
	r.closed = true
	if r.stream != nil {
		_ = r.stream.Close()
	}
}

func (r *streamReader) flushOpenTools() {
	if len(r.toolStarted) == 0 {
		return
	}
	indices := make([]int, 0, len(r.toolStarted))
	for idx := range r.toolStarted {
		if !r.toolEnded[idx] {
			indices = append(indices, idx)
		}
	}
	sort.Ints(indices)
	for _, idx := range indices {
		r.toolEnded[idx] = true
		r.pending = append(r.pending, ai.StreamEvent{
			Kind:       ai.StreamKindToolCallEnd,
			ToolCallID: r.toolCallID[idx],
		})
	}
}

func (r *streamReader) buildFinishEvent() ai.StreamEvent {
	out := completionToGenOut(&r.acc.ChatCompletion)
	reason := r.finishReason
	if out == nil {
		if reason == "" {
			reason = ai.FinishUnknown
		}
		out = &ai.GenOut{
			FinishReason: reason,
		}
	} else {
		if reason != "" && (out.FinishReason == "" || out.FinishReason == ai.FinishUnknown) {
			out.FinishReason = reason
		}
		reason = out.FinishReason
	}
	u := out.Usage
	if r.hasUsage {
		u = r.finalUsage
		out.Usage = u
	}
	return ai.StreamEvent{
		Kind: ai.StreamKindFinish,
		Finish: &ai.StreamFinish{
			Reason: reason,
			Usage:  u,
			Out:    out,
		},
	}
}

func (r *streamReader) Next(ctx context.Context) (ai.StreamEvent, error) {
	for {
		select {
		case <-ctx.Done():
			r.finished = true
			r.closeUnderlying()
			return ai.StreamEvent{}, ctx.Err()
		default:
		}
		if len(r.pending) > 0 {
			ev := r.pending[0]
			r.pending = r.pending[1:]
			if ev.Kind == ai.StreamKindFinish {
				r.finished = true
				r.closeUnderlying()
			}
			return ev, nil
		}
		if r.finished {
			return ai.StreamEvent{}, io.EOF
		}

		if !r.stream.Next() {
			r.closeUnderlying()
			if err := r.stream.Err(); err != nil {
				r.finished = true
				return ai.StreamEvent{Kind: ai.StreamKindError, Err: err}, nil
			}
			if r.acc.ID != "" || r.sawFinishReason || r.hasUsage {
				r.flushOpenTools()
				r.pending = append(r.pending, r.buildFinishEvent())
				continue
			}
			r.finished = true
			return ai.StreamEvent{}, io.EOF
		}

		chunk := r.stream.Current()
		if !r.acc.AddChunk(chunk) {
			// Accumulator returns false when chunk cannot be merged; keep going unless stream errored,
			// since some OpenAI-compatible gateways send trailing usage chunks with empty choices.
		}

		if chunk.Usage.TotalTokens != 0 || chunk.Usage.PromptTokens != 0 || chunk.Usage.CompletionTokens != 0 {
			r.finalUsage = ai.Usage{
				PromptTokens:         chunk.Usage.PromptTokens,
				CompletionTokens:     chunk.Usage.CompletionTokens,
				TotalTokens:          chunk.Usage.TotalTokens,
				CacheReadInputTokens: chunk.Usage.PromptTokensDetails.CachedTokens,
				ReasoningTokens:      chunk.Usage.CompletionTokensDetails.ReasoningTokens,
			}
			if r.finalUsage.TotalTokens == 0 {
				r.finalUsage.TotalTokens = r.finalUsage.PromptTokens + r.finalUsage.CompletionTokens
			}
			r.hasUsage = true
		}

		if len(chunk.Choices) == 0 {
			if r.sawFinishReason && r.hasUsage {
				r.flushOpenTools()
				r.pending = append(r.pending, r.buildFinishEvent())
			}
			continue
		}

		ch := chunk.Choices[0]
		d := ch.Delta
		if d.Content != "" {
			r.pending = append(r.pending, ai.StreamEvent{Kind: ai.StreamKindTextDelta, Text: d.Content})
		}
		if r.toolStarted == nil {
			r.toolStarted = map[int]bool{}
			r.toolEnded = map[int]bool{}
			r.toolCallID = map[int]string{}
		}
		for _, tc := range d.ToolCalls {
			idx := int(tc.Index)
			if !r.toolStarted[idx] && (tc.ID != "" || tc.Function.Name != "") {
				r.toolStarted[idx] = true
				id := tc.ID
				name := ai.SanitizeToolName(tc.Function.Name)
				r.toolCallID[idx] = id
				r.pending = append(r.pending, ai.StreamEvent{
					Kind:       ai.StreamKindToolCallStart,
					ToolCallID: id,
					ToolName:   name,
				})
			}
			if tc.Function.Arguments != "" {
				r.pending = append(r.pending, ai.StreamEvent{
					Kind:          ai.StreamKindToolCallDelta,
					ToolCallID:    r.toolCallID[idx],
					ToolArgsDelta: tc.Function.Arguments,
				})
			}
		}

		if ch.FinishReason != "" {
			r.sawFinishReason = true
			r.finishReason = finishReasonOpenAI(ch.FinishReason)
			r.flushOpenTools()
			// Do not emit StreamKindFinish yet: when stream_options.include_usage=true,
			// OpenAI sends usage in a trailing chunk with choices=[] right before EOF.
		}
	}
}
