package openai

import (
	"context"

	"github.com/chenyan/wheels/ai"
)

// Generate 调用 Chat Completions 非流式接口。
func (c *Client) Generate(ctx context.Context, req *ai.Gen) (*ai.GenOut, error) {
	system, msgs, err := ai.Prepare(req)
	if err != nil {
		return nil, err
	}
	params, err := buildChatParams(req, system, msgs)
	if err != nil {
		return nil, err
	}
	chat, err := c.API.Chat.Completions.New(ctx, params)
	if err != nil {
		return nil, err
	}
	return completionToGenOut(chat), nil
}
