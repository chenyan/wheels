package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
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

func DiffApply(ctx context.Context, input json.RawMessage, onData func(data string)) (string, error) {
	return defaultToolbox().DiffApply(ctx, input, onData)
}

func (tb *Toolbox) DiffApply(ctx context.Context, input json.RawMessage, onData func(data string)) (string, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return "", err
		}
	}
	diffApplyInput, err := ParseInput[DiffApplyInput](msgOrEmpty(input))
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(diffApplyInput.Path) == "" {
		return "", errors.New("path must be provided")
	}

	root, absWD, err := openWorkdirRoot(tb.cfg.Workdir)
	if err != nil {
		return "", err
	}
	defer root.Close()

	relPath, err := resolveRelPathInRoot(absWD, diffApplyInput.Path)
	if err != nil {
		return "", err
	}

	emitData(onData, fmt.Sprintf("DiffApply(%s)", diffApplyInput.Path))
	patchFiles, _, err := gitdiff.Parse(strings.NewReader(diffApplyInput.Diff))
	if err != nil {
		return "", err
	}

	if len(patchFiles) == 0 {
		return "", errors.New("diff contains no file patches")
	}
	if len(patchFiles) > 1 {
		return "", errors.New("diff contains multiple files")
	}

	if patchFiles[0].OldName != diffApplyInput.Path {
		return "", errors.New("diff does not apply to the given file: " + patchFiles[0].OldName + " != " + diffApplyInput.Path)
	}

	src, err := root.Open(relPath)
	if err != nil {
		return "", err
	}
	perm := fs.FileMode(0o644)
	if info, statErr := src.Stat(); statErr == nil {
		perm = info.Mode().Perm()
	}

	var out bytes.Buffer
	applyErr := gitdiff.Apply(&out, src, patchFiles[0])
	closeErr := src.Close()
	if applyErr != nil {
		return "", applyErr
	}
	if closeErr != nil {
		return "", closeErr
	}

	if err := writeRootFileAtomic(root, relPath, out.Bytes(), perm); err != nil {
		return "", err
	}
	return "Ok", nil
}

func msgOrEmpty(b json.RawMessage) json.RawMessage {
	if len(b) == 0 {
		return json.RawMessage("{}")
	}
	return b
}
