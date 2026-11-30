package ai

import (
	"context"
	"errors"
	"io"
)

func LLM(ctx context.Context, p Provider, model string, prompt string, stream bool, onText func(text string)) error {
	return LLM2(ctx, p, model, "", prompt, stream, onText)
}

func LLM2(ctx context.Context, p Provider, model string, system string, prompt string, stream bool, onText func(text string)) error {
	if stream {
		reader, err := p.Stream(ctx, &Gen{Model: model, System: system, Messages: []ModelMessage{UserText(prompt)}})
		if err != nil {
			return err
		}
		defer reader.Close()

		for {
			event, err := reader.Next(ctx)
			if err != nil {
				if errors.Is(err, io.EOF) {
					return nil
				}
				return err
			}
			switch event.Kind {
			case StreamKindTextDelta:
				if onText != nil && event.Text != "" {
					onText(event.Text)
				}
			case StreamKindError:
				if event.Err != nil {
					return event.Err
				}
			}
		}
	}
	out, err := p.Generate(ctx, &Gen{
		Model:  model,
		System: system,
		Messages: []ModelMessage{
			UserText(prompt),
		},
	})
	if err != nil {
		return err
	}
	if onText != nil && out != nil {
		onText(out.Text)
	}
	return nil
}
