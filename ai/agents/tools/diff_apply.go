package tools

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/bluekeyes/go-gitdiff/gitdiff"
)

var DiffApplyToolDef = Tool{
	Name:        "diff_apply",
	Description: "Apply a diff to a single file",
	InputSchema: GenerateSchema[DiffApplyInput](),
	Function:    DiffApply,
}

type DiffApplyInput struct {
	Path string `json:"path" jsonschema_description:"The relative path to the file to apply the diff to."`
	Diff string `json:"diff" jsonschema_description:"The diff to apply to the file."`
}

func DiffApply(input json.RawMessage, printMessage func(message string)) (string, error) {
	diffApplyInput, err := ParseInput[DiffApplyInput](input)
	if err != nil {
		return "", err
	}

	printMessage(fmt.Sprintf("DiffApply(%s)", diffApplyInput.Path))
	files, _, err := gitdiff.Parse(strings.NewReader(diffApplyInput.Diff))
	if err != nil {
		return "", err
	}

	if len(files) != 1 {
		return "", errors.New("diff contains multiple files")
	}

	if files[0].OldName != diffApplyInput.Path {
		return "", errors.New("diff does not apply to the given file: " + files[0].OldName + " != " + diffApplyInput.Path)
	}

	src, err := os.Open(diffApplyInput.Path)
	if err != nil {
		return "", err
	}

	var out bytes.Buffer
	err = gitdiff.Apply(&out, src, files[0])
	if err != nil {
		return "", err
	}

	err = os.WriteFile(diffApplyInput.Path, out.Bytes(), 0644)
	if err != nil {
		return "", err
	}
	return "Ok", nil
}
