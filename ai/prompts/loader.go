package prompts

import (
	"bytes"
	"text/template"

	"github.com/chenyan/wheels/flow"
)

func LoadString(prompt string, variables map[string]any) string {
	tpl, err := template.New("prompt").Parse(prompt)
	flow.PanicIfError(err, "failed to parse prompt template")
	var buf bytes.Buffer
	err = tpl.Execute(&buf, variables)
	flow.PanicIfError(err, "failed to execute prompt template")
	return buf.String()
}
