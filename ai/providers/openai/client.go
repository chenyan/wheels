// Package openai 实现 [github.com/chenyan/wheels/ai.Provider]，基于 OpenAI Chat Completions 与 Images API。
package openai

import (
	oai "github.com/openai/openai-go"
)

// Client 封装 OpenAI 官方 SDK 客户端。
type Client struct {
	API *oai.Client
	// DisableStreamUsage 为 true 时不在流式请求中附带 stream_options.include_usage=true（用于兼容不支持该字段的旧代理）。
	DisableStreamUsage bool
}

// New 使用已配置好的 [*oai.Client]（例如 oai.NewClient(option.WithAPIKey(...))）。
func New(api *oai.Client) *Client {
	return &Client{API: api}
}
