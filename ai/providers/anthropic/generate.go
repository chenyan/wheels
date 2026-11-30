package anthropic

import (
	"context"

	"github.com/chenyan/wheels/ai"
)

// Generate 调用 Messages 非流式 API。
func (c *Client) Generate(ctx context.Context, req *ai.Gen) (*ai.GenOut, error) {
	system, msgs, err := ai.Prepare(req)
	if err != nil {
		return nil, err
	}
	params, err := buildParams(req, system, msgs, c.DefaultMaxTokens)
	if err != nil {
		return nil, err
	}
	msg, err := c.API.Messages.New(ctx, params)
	if err != nil {
		return nil, err
	}
	return messageToGenOut(msg), nil
}
