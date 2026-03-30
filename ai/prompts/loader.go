package prompts

import (
	"bytes"
	"text/template"

	"github.com/chenyan/wheels/flow"
)

func LoadString(prompt string, vars map[string]any) string {
	tpl, err := template.New("prompt").Parse(prompt)
	flow.PanicIfError(err, "failed to parse prompt template")
	var buf bytes.Buffer
	err = tpl.Execute(&buf, vars)
	flow.PanicIfError(err, "failed to execute prompt template")
	return buf.String()
}
