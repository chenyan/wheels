package tools

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/chenyan/wheels/files"
)

var EditFileToolDef = Tool{
	Name: "edit_file",
	Description: `Make edits to a text file.

Replaces 'old_str' with 'new_str' in the given file. 'old_str' and 'new_str' MUST be different from each other.

If the file specified with path doesn't exist, it will be created.`,
	InputSchema: GenerateSchema[EditFileInput](),
	Function:    EditFile,
}

type EditFileInput struct {
	Path   string `json:"path" jsonschema_description:"The relative path to the file to edit."`
	OldStr string `json:"old_str" jsonschema_description:"The old string to replace."`
	NewStr string `json:"new_str" jsonschema_description:"The new string to replace with."`
}

var EditFileInputSchema = GenerateSchema[EditFileInput]()

func EditFile(input json.RawMessage, printMessage func(message string)) (string, error) {
	editFileInput, err := ParseInput[EditFileInput](input)
	if err != nil {
		return "", err
	}
	if editFileInput.Path == "" || editFileInput.OldStr == editFileInput.NewStr {
		return "", errors.New("path and old_str must be provided and must be different")
	}
	safePath, err := files.SafePath(editFileInput.Path, Workdir)
	if err != nil {
		return "", err
	}
	content, err := os.ReadFile(safePath)
	if err != nil {
		if os.IsNotExist(err) && editFileInput.OldStr == "" {
			return createNewFile(safePath, editFileInput.NewStr)
		}
		return "", err
	}
	oldContent := string(content)
	newContent := strings.Replace(oldContent, editFileInput.OldStr, editFileInput.NewStr, -1)
	printMessage(fmt.Sprintf("Edit(%s) -> %d bytes", editFileInput.Path, len(newContent)))
	if newContent == oldContent && editFileInput.OldStr != "" {
		return "", errors.New("old_str not found in the file")
	}
	err = os.WriteFile(safePath, []byte(newContent), 0644)
	if err != nil {
		return "", err
	}
	return "Ok", nil
}

func createNewFile(path string, content string) (string, error) {
	err := os.WriteFile(path, []byte(content), 0644)
	if err != nil {
		return "", err
	}
	return "", nil
}
