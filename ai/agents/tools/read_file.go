package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

var (
	ReadMaxLines = 1000
)

// ReadFileInput matches common agent Read tools: path plus optional offset (lines to skip) and limit (max lines).
type ReadFileInput struct {
	Path   string `json:"path" jsonschema_description:"Relative path to a text file under the workspace (not a directory)."`
	Offset int    `json:"offset,omitempty" jsonschema_description:"0-based count of lines to skip from the file start. Omit or 0 = start at first line. After reading the first chunk, set offset to the number of lines already read (e.g. 1000 for the next page)." jsonschema:"minimum=0"`
	Limit  int    `json:"limit,omitempty" jsonschema_description:"Maximum lines to return after skipping offset. Omit or 0 = default 1000. Hard cap 1000." jsonschema:"minimum=0,maximum=1000"`
}

var ReadFileToolDef = Tool{
	Name:        "read_file",
	Description: "Read a text file by relative path. Default: read from the start for up to 1000 lines—pass only path. For long files, use offset (0-based lines to skip) and limit (max lines per call), e.g. second page offset=1000. Numeric fields must be JSON numbers. Not for directories.",
	InputSchema: GenerateSchema[ReadFileInput](),
	Function:    ReadFile,
}

// resolveReadLineRange maps offset/limit to inclusive 1-based [from,to].
func resolveReadLineRange(p ReadFileInput) (from, to int) {
	return resolveReadLineRangeWithCap(p, ReadMaxLines)
}

func resolveReadLineRangeWithCap(p ReadFileInput, maxLines int) (from, to int) {
	if maxLines <= 0 {
		maxLines = 1000
	}
	offset := max(p.Offset, 0)
	limit := p.Limit
	if limit <= 0 {
		limit = maxLines
	}
	if limit > maxLines {
		limit = maxLines
	}
	from = offset + 1
	to = from + limit - 1
	return from, to
}

func ReadFile(ctx context.Context, msg json.RawMessage, onData func(data string)) (string, error) {
	return defaultToolbox().ReadFile(ctx, msg, onData)
}

func (tb *Toolbox) ReadFile(ctx context.Context, msg json.RawMessage, onData func(data string)) (string, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return "", err
		}
	}
	input, err := ParseInput[ReadFileInput](msg)
	if err != nil {
		return "", err
	}
	root, absWD, err := openWorkdirRoot(tb.cfg.Workdir)
	if err != nil {
		return "", err
	}
	defer root.Close()

	relPath, err := resolveRelPathInRoot(absWD, input.Path)
	if err != nil {
		return "", err
	}

	from, to := resolveReadLineRangeWithCap(*input, tb.cfg.ReadMaxLines)
	lines, err := readRootTextLines(root, relPath, from, to)
	if err != nil {
		return "", err
	}
	emitData(onData, fmt.Sprintf("Read(%s: L%d-%d) -> %d lines", input.Path, from, to, len(lines)))
	for _, line := range lines {
		emitData(onData, line)
	}
	return strings.Join(lines, "\n"), nil
}
