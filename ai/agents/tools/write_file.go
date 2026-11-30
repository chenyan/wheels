package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

type WriteFileInput struct {
	Path    string `json:"path" jsonschema_description:"The relative path to the file to write."`
	Content string `json:"content" jsonschema_description:"The content to write to the file (may be empty)."`
}

var WriteFileToolDef = Tool{
	Name:        "write_file",
	Description: "Write the given content to the file at the given path (creates parent directories as needed).",
	InputSchema: GenerateSchema[WriteFileInput](),
	Function:    WriteFile,
}

func WriteFile(ctx context.Context, input json.RawMessage, onData func(data string)) (string, error) {
	return defaultToolbox().WriteFile(ctx, input, onData)
}

func (tb *Toolbox) WriteFile(ctx context.Context, input json.RawMessage, onData func(data string)) (string, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return "", err
		}
	}
	var writeFileInput WriteFileInput
	err := json.Unmarshal(input, &writeFileInput)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(writeFileInput.Path) == "" {
		return "", errors.New("path must be provided")
	}

	root, absWD, err := openWorkdirRoot(tb.cfg.Workdir)
	if err != nil {
		return "", err
	}
	defer root.Close()

	relPath, err := resolveRelPathInRoot(absWD, writeFileInput.Path)
	if err != nil {
		return "", err
	}

	perm := fs.FileMode(0o644)
	if info, statErr := root.Stat(relPath); statErr == nil {
		if info.IsDir() {
			return "", fmt.Errorf("path is a directory: %s", writeFileInput.Path)
		}
		perm = info.Mode().Perm()
	}

	emitData(onData, fmt.Sprintf("Write(%s) -> %d bytes", writeFileInput.Path, len(writeFileInput.Content)))
	if err := writeRootFileAtomic(root, relPath, []byte(writeFileInput.Content), perm); err != nil {
		return "", fmt.Errorf("failed to write file: %w", err)
	}
	return "Ok", nil
}
