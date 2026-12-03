package openai

import (
	"context"
	"errors"

	oai "github.com/openai/openai-go"
	"github.com/openai/openai-go/packages/param"

	"github.com/chenyan/wheels/ai"
)

// GenerateImage 调用 Images generations 接口。
func (c *Client) GenerateImage(ctx context.Context, req *ai.Img) (*ai.ImgOut, error) {
	if req == nil || req.Prompt == "" {
		return nil, errors.New("openai: empty image prompt")
	}
	params := oai.ImageGenerateParams{
		Prompt: req.Prompt,
	}
	if req.Model != "" {
		params.Model = oai.ImageModel(req.Model)
	}
	if req.N > 0 {
		params.N = param.NewOpt(int64(req.N))
	}
	if req.Size != "" {
		params.Size = oai.ImageGenerateParamsSize(req.Size)
	}
	if req.Quality != "" {
		params.Quality = oai.ImageGenerateParamsQuality(req.Quality)
	}
	if req.ResponseFormat != "" {
		params.ResponseFormat = oai.ImageGenerateParamsResponseFormat(req.ResponseFormat)
	}
	resp, err := c.API.Images.Generate(ctx, params)
	if err != nil {
		return nil, err
	}
	out := &ai.ImgOut{}
	for _, im := range resp.Data {
		out.Images = append(out.Images, ai.ImageOutput{
			URL:     im.URL,
			B64JSON: im.B64JSON,
		})
	}
	if resp.Usage.TotalTokens != 0 || resp.Usage.InputTokens != 0 || resp.Usage.OutputTokens != 0 {
		u := ai.Usage{
			PromptTokens:     resp.Usage.InputTokens,
			CompletionTokens: resp.Usage.OutputTokens,
			TotalTokens:      resp.Usage.TotalTokens,
		}.Normalized()
		out.Usage = &u
	}
	return out, nil
}
