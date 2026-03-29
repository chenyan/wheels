package ai

import "context"

// TextGenerator 非流式文本生成（可含工具调用）。
type TextGenerator interface {
	Generate(ctx context.Context, req *Gen) (*GenOut, error)
}

// TextStreamer 流式文本（可含工具调用增量）。
type TextStreamer interface {
	Stream(ctx context.Context, req *Gen) (StreamReader, error)
}

// ImageGenerator 图像生成。
type ImageGenerator interface {
	GenerateImage(ctx context.Context, req *Img) (*ImgOut, error)
}

// Provider 聚合三种能力；图像不支持时可对 GenerateImage 固定返回 ErrUnsupported。
type Provider interface {
	TextGenerator
	TextStreamer
	ImageGenerator
}
