package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

var EditFileToolDef = Tool{
	Name: "edit_file",
	Description: `Make edits to a text file.

Replaces 'old_str' with 'new_str' in the given file. 'old_str' and 'new_str' MUST be different from each other.
By default 'old_str' must match exactly once; set 'replace_all' to true to replace all occurrences.

If the file specified with path doesn't exist and old_str is empty, it will be created.`,
	InputSchema: GenerateSchema[EditFileInput](),
	Function:    EditFile,
}

type EditFileInput struct {
	Path       string `json:"path" jsonschema_description:"The relative path to the file to edit."`
	OldStr     string `json:"old_str" jsonschema_description:"The old string to replace (leave empty only when creating a new file)."`
	NewStr     string `json:"new_str" jsonschema_description:"The new string to replace with."`
	ReplaceAll bool   `json:"replace_all,omitempty" jsonschema_description:"When true, replace all occurrences of old_str instead of requiring a unique match."`
}

var EditFileInputSchema = GenerateSchema[EditFileInput]()

func EditFile(ctx context.Context, input json.RawMessage, onData func(data string)) (string, error) {
	return defaultToolbox().EditFile(ctx, input, onData)
}

func (tb *Toolbox) EditFile(ctx context.Context, input json.RawMessage, onData func(data string)) (string, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return "", err
		}
	}
	editFileInput, err := ParseInput[EditFileInput](input)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(editFileInput.Path) == "" || editFileInput.OldStr == editFileInput.NewStr {
		return "", errors.New("path and old_str must be provided and must be different")
	}

	root, absWD, err := openWorkdirRoot(tb.cfg.Workdir)
	if err != nil {
		return "", err
	}
	defer root.Close()

	relPath, err := resolveRelPathInRoot(absWD, editFileInput.Path)
	if err != nil {
		return "", err
	}

	content, err := root.ReadFile(relPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && editFileInput.OldStr == "" {
			emitData(onData, fmt.Sprintf("Create(%s) -> %d bytes", editFileInput.Path, len(editFileInput.NewStr)))
			if werr := writeRootFileAtomic(root, relPath, []byte(editFileInput.NewStr), 0o644); werr != nil {
				return "", werr
			}
			return "Ok", nil
		}
		return "", err
	}

	perm := fs.FileMode(0o644)
	if info, statErr := root.Stat(relPath); statErr == nil {
		perm = info.Mode().Perm()
	}

	oldContent := string(content)
	if editFileInput.OldStr == "" {
		return "", errors.New("old_str must be non-empty when editing an existing file")
	}
	count := strings.Count(oldContent, editFileInput.OldStr)
	if count == 0 {
		return "", errors.New("old_str not found in the file")
	}
	if count > 1 && !editFileInput.ReplaceAll {
		return "", fmt.Errorf("old_str matched %d times; provide more surrounding context to make it unique or set replace_all=true", count)
	}

	replaceN := 1
	if editFileInput.ReplaceAll {
		replaceN = -1
	}
	newContent := strings.Replace(oldContent, editFileInput.OldStr, editFileInput.NewStr, replaceN)
	emitData(onData, fmt.Sprintf("Edit(%s) -> %d bytes", editFileInput.Path, len(newContent)))
	if err := writeRootFileAtomic(root, relPath, []byte(newContent), perm); err != nil {
		return "", err
	}
	return "Ok", nil
}
