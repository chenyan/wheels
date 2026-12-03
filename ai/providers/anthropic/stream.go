package anthropic

import (
	"context"
	"io"

	claude "github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/packages/ssestream"
	"github.com/chenyan/wheels/ai"
)

// Stream 使用 Messages 流式 API，事件语义见 [ai.StreamEvent]。
func (c *Client) Stream(ctx context.Context, req *ai.Gen) (ai.StreamReader, error) {
	system, msgs, err := ai.Prepare(req)
	if err != nil {
		return nil, err
	}
	params, err := buildParams(req, system, msgs, c.DefaultMaxTokens)
	if err != nil {
		return nil, err
	}
	stream := c.API.Messages.NewStreaming(ctx, params)
	return &streamReader{stream: stream}, nil
}

type streamReader struct {
	stream      *ssestream.Stream[claude.MessageStreamEventUnion]
	acc         claude.Message
	pending     []ai.StreamEvent
	finished    bool
	closed      bool
	lastToolID  string
	inToolBlock bool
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
			if r.finished {
				return ai.StreamEvent{}, io.EOF
			}
			out := messageToGenOut(&r.acc)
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

		ev := r.stream.Current()
		if err := r.acc.Accumulate(ev); err != nil {
			r.finished = true
			r.closeUnderlying()
			return ai.StreamEvent{Kind: ai.StreamKindError, Err: err}, nil
		}

		switch v := ev.AsAny().(type) {
		case claude.MessageDeltaEvent:
			// anthropic-sdk-go's Message.Accumulate only updates OutputTokens on MessageDeltaEvent.
			// Merge cumulative input/cache token counts when reported in message_delta (e.g. server tools
			// or Anthropic-compatible gateways that report final input/cache usage at stream end).
			if v.Usage.InputTokens > 0 {
				r.acc.Usage.InputTokens = v.Usage.InputTokens
			}
			if v.Usage.CacheCreationInputTokens > 0 {
				r.acc.Usage.CacheCreationInputTokens = v.Usage.CacheCreationInputTokens
			}
			if v.Usage.CacheReadInputTokens > 0 {
				r.acc.Usage.CacheReadInputTokens = v.Usage.CacheReadInputTokens
			}
		case claude.MessageStopEvent:
			out := messageToGenOut(&r.acc)
			r.finished = true
			r.closeUnderlying()
			return ai.StreamEvent{
				Kind: ai.StreamKindFinish,
				Finish: &ai.StreamFinish{
					Reason: out.FinishReason,
					Usage:  out.Usage,
					Out:    out,
				},
			}, nil
		case claude.ContentBlockStartEvent:
			if v.ContentBlock.Type == "tool_use" {
				tu := v.ContentBlock.AsToolUse()
				r.lastToolID = tu.ID
				r.inToolBlock = true
				return ai.StreamEvent{
					Kind:       ai.StreamKindToolCallStart,
					ToolCallID: tu.ID,
					ToolName:   ai.SanitizeToolName(tu.Name),
				}, nil
			}
		case claude.ContentBlockDeltaEvent:
			switch d := v.Delta.AsAny().(type) {
			case claude.TextDelta:
				if d.Text != "" {
					return ai.StreamEvent{Kind: ai.StreamKindTextDelta, Text: d.Text}, nil
				}
			case claude.ThinkingDelta:
				if d.Thinking != "" {
					return ai.StreamEvent{Kind: ai.StreamKindThinkingDelta, Thinking: d.Thinking}, nil
				}
			case claude.InputJSONDelta:
				if d.PartialJSON != "" {
					return ai.StreamEvent{
						Kind:          ai.StreamKindToolCallDelta,
						ToolCallID:    r.lastToolID,
						ToolArgsDelta: d.PartialJSON,
					}, nil
				}
			}
		case claude.ContentBlockStopEvent:
			if r.inToolBlock {
				r.inToolBlock = false
				id := r.lastToolID
				r.lastToolID = ""
				return ai.StreamEvent{Kind: ai.StreamKindToolCallEnd, ToolCallID: id}, nil
			}
		}
	}
}
