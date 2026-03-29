package tools

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/chenyan/wheels/files"
)

type WriteFileInput struct {
	Path    string `json:"path" jsonschema_description:"The relative path to the file to write."`
	Content string `json:"content" jsonschema_description:"The content to write to the file."`
}

var WriteFileToolDef = Tool{
	Name:        "write_file",
	Description: "Write the given content to the file at the given path.",
	InputSchema: GenerateSchema[WriteFileInput](),
	Function:    WriteFile,
}

func WriteFile(input json.RawMessage, printMessage func(message string)) (string, error) {
	var writeFileInput WriteFileInput
	err := json.Unmarshal(input, &writeFileInput)
	if err != nil {
		return "", err
	}
	if writeFileInput.Path == "" || writeFileInput.Content == "" {
		return "", errors.New("path and content must be provided")
	}
	safePath, err := files.SafePath(writeFileInput.Path, Workdir)
	if err != nil {
		return "", err
	}
	printMessage(fmt.Sprintf("Write(%s) -> %d bytes", writeFileInput.Path, len(writeFileInput.Content)))
	err = os.WriteFile(safePath, []byte(writeFileInput.Content), 0644)
	if err != nil {
		return "", fmt.Errorf("failed to write file: %w", err)
	}
	return "Ok", nil
}
