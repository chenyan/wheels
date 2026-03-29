package openai

import (
	"context"
	"io"

	oai "github.com/openai/openai-go"
	"github.com/openai/openai-go/packages/ssestream"
	"github.com/chenyan/wheels/ai"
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
	stream := c.API.Chat.Completions.NewStreaming(ctx, params)
	return &streamReader{stream: stream}, nil
}

type streamReader struct {
	stream   *ssestream.Stream[oai.ChatCompletionChunk]
	acc      oai.ChatCompletionAccumulator
	pending  []ai.StreamEvent
	finished bool

	toolStarted map[int]bool
	toolEnded   map[int]bool
	toolCallID  map[int]string
}

func (r *streamReader) Next(ctx context.Context) (ai.StreamEvent, error) {
	for {
		select {
		case <-ctx.Done():
			return ai.StreamEvent{}, ctx.Err()
		default:
		}
		if r.finished {
			return ai.StreamEvent{}, io.EOF
		}
		if len(r.pending) > 0 {
			ev := r.pending[0]
			r.pending = r.pending[1:]
			if ev.Kind == ai.StreamKindFinish {
				r.finished = true
			}
			return ev, nil
		}

		if !r.stream.Next() {
			if err := r.stream.Err(); err != nil {
				r.finished = true
				return ai.StreamEvent{Kind: ai.StreamKindError, Err: err}, nil
			}
			if r.acc.ID != "" {
				out := completionToGenOut(&r.acc.ChatCompletion)
				r.finished = true
				return ai.StreamEvent{
					Kind: ai.StreamKindFinish,
					Finish: &ai.StreamFinish{
						Reason: out.FinishReason,
						Usage:  out.Usage,
						Out:    out,
					},
				}, nil
			}
			r.finished = true
			return ai.StreamEvent{}, io.EOF
		}

		chunk := r.stream.Current()
		_ = r.acc.AddChunk(chunk)

		if len(chunk.Choices) == 0 {
			if chunk.Usage.TotalTokens != 0 {
				u := ai.Usage{
					PromptTokens:     chunk.Usage.PromptTokens,
					CompletionTokens: chunk.Usage.CompletionTokens,
					TotalTokens:      chunk.Usage.TotalTokens,
				}
				var out *ai.GenOut
				if r.acc.ID != "" {
					out = completionToGenOut(&r.acc.ChatCompletion)
					if out != nil {
						out.Usage = u
					}
				}
				r.pending = append(r.pending, ai.StreamEvent{
					Kind: ai.StreamKindFinish,
					Finish: &ai.StreamFinish{
						Reason: ai.FinishUnknown,
						Usage:  u,
						Out:    out,
					},
				})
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
				name := tc.Function.Name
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
			for idx := range r.toolStarted {
				if r.toolEnded[idx] {
					continue
				}
				r.toolEnded[idx] = true
				r.pending = append(r.pending, ai.StreamEvent{
					Kind:       ai.StreamKindToolCallEnd,
					ToolCallID: r.toolCallID[idx],
				})
			}
			out := completionToGenOut(&r.acc.ChatCompletion)
			if out == nil {
				out = &ai.GenOut{FinishReason: finishReasonOpenAI(ch.FinishReason)}
			}
			u := out.Usage
			if chunk.Usage.TotalTokens != 0 {
				u = ai.Usage{
					PromptTokens:     chunk.Usage.PromptTokens,
					CompletionTokens: chunk.Usage.CompletionTokens,
					TotalTokens:      chunk.Usage.TotalTokens,
				}
				out.Usage = u
			}
			r.pending = append(r.pending, ai.StreamEvent{
				Kind: ai.StreamKindFinish,
				Finish: &ai.StreamFinish{
					Reason: out.FinishReason,
					Usage:  u,
					Out:    out,
				},
			})
		}
	}
}
