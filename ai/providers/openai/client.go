// Package openai 实现 [github.com/chenyan/wheels/ai.Provider]，基于 OpenAI Chat Completions 与 Images API。
package openai

import (
	oai "github.com/openai/openai-go"
)

// Client 封装 OpenAI 官方 SDK 客户端。
type Client struct {
	API *oai.Client
}

// New 使用已配置好的 [*oai.Client]（例如 oai.NewClient(option.WithAPIKey(...))）。
func New(api *oai.Client) *Client {
	return &Client{API: api}
}
