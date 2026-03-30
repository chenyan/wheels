package tui

import (
	"charm.land/glamour/v2"
	"charm.land/glamour/v2/styles"
)

var (
	MarkdownRenderOptions = glamour.WithStyles(styles.DraculaStyleConfig)
)

func Markdown(text string) string {
	r, _ := glamour.NewTermRenderer(MarkdownRenderOptions)
	rendered, err := r.Render(text)
	if err != nil {
		rendered = text
	}
	return rendered
}
