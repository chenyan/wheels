package anthropic

import (
	"context"

	"github.com/chenyan/wheels/ai"
)

// GenerateImage 当前 Anthropic 公开 API 无与 OpenAI Images 对等的独立端点，固定返回 [ai.ErrUnsupported]。
func (c *Client) GenerateImage(ctx context.Context, req *ai.Img) (*ai.ImgOut, error) {
	_ = c
	_ = ctx
	_ = req
	return nil, ai.ErrUnsupported
}
