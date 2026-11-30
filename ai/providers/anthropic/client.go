// Package anthropic 实现 [github.com/chenyan/wheels/ai.Provider]，基于 Anthropic Messages API。
package anthropic

import (
	claude "github.com/anthropics/anthropic-sdk-go"
)

// Client 封装 Anthropic SDK 客户端，实现 ai.TextGenerator、ai.TextStreamer、ai.ImageGenerator。
type Client struct {
	API *claude.Client
	// DefaultMaxTokens 在请求未指定 MaxTokens 时使用的默认上限（<=0 时回退为 4096）。
	DefaultMaxTokens int64
}

// New 使用已配置好的 [claude.Client]（例如 anthropic.NewClient()）。
func New(api *claude.Client) *Client {
	return &Client{API: api}
}
