package tools

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/chenyan/wheels/ai"
)

const (
	defaultGrepMaxResults = 100
	hardGrepMaxResults    = 500
	grepMaxLineRunes      = 500
)

type GrepInput struct {
	Pattern         string `json:"pattern" jsonschema_description:"Regular expression pattern to search for."`
	Path            string `json:"path,omitempty" jsonschema_description:"Optional relative directory or file path under the workspace. Omit to search workspace root."`
	Glob            string `json:"glob,omitempty" jsonschema_description:"Optional glob filter for file names (e.g. '*.go', '**/*.md')."`
	CaseInsensitive bool   `json:"case_insensitive,omitempty" jsonschema_description:"When true, perform case-insensitive matching."`
	MaxResults      int    `json:"max_results,omitempty" jsonschema_description:"Maximum matching lines to return (default 100, cap 500)." jsonschema:"minimum=0,maximum=500"`
}

var GrepToolDef = Tool{
	Name:        "grep",
	Description: "Search text files under the workspace using a regular expression. Skips binary files, .git, and node_modules. Returns matches as path:line:content.",
	InputSchema: GenerateSchema[GrepInput](),
	Function:    Grep,
}

func Grep(ctx context.Context, msg json.RawMessage, onData func(data string)) (string, error) {
	return defaultToolbox().Grep(ctx, msg, onData)
}

func (tb *Toolbox) Grep(ctx context.Context, msg json.RawMessage, onData func(data string)) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	in, err := ParseInput[GrepInput](msg)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(in.Pattern) == "" {
		return "", errors.New("pattern must be provided")
	}

	expr := in.Pattern
	if in.CaseInsensitive {
		expr = "(?i)" + expr
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		return "", fmt.Errorf("invalid regex pattern: %w", err)
	}

	maxRes := in.MaxResults
	if maxRes <= 0 {
		maxRes = defaultGrepMaxResults
	}
	if maxRes > hardGrepMaxResults {
		maxRes = hardGrepMaxResults
	}

	var globPat string
	if strings.TrimSpace(in.Glob) != "" {
		globPat = filepath.ToSlash(normalizeGlobPattern(in.Glob))
		if _, err := doublestar.Match(globPat, "probe"); err != nil {
			return "", fmt.Errorf("invalid glob filter: %w", err)
		}
	}

	root, absWorkdir, err := openWorkdirRoot(tb.cfg.Workdir)
	if err != nil {
		return "", err
	}
	defer root.Close()

	targetRel := "."
	if strings.TrimSpace(in.Path) != "" {
		targetRel, err = resolveRelPathInRoot(absWorkdir, in.Path)
		if err != nil {
			return "", err
		}
	}

	emitData(onData, fmt.Sprintf("Grep(%s) in %s", in.Pattern, targetRel))

	var results []string
	truncated := false

	scanFile := func(displayPath string, openFn func() (fs.File, error)) error {
		f, oerr := openFn()
		if oerr != nil {
			return nil
		}
		defer f.Close()

		br := bufio.NewReaderSize(f, 32*1024)
		peek, _ := br.Peek(binaryProbeSize)
		if bytes.Contains(peek, []byte{0}) {
			return nil
		}

		lineNo := 0
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			raw, rerr := br.ReadBytes('\n')
			if rerr != nil && !errors.Is(rerr, io.EOF) {
				return nil
			}
			if len(raw) == 0 && errors.Is(rerr, io.EOF) {
				break
			}
			lineNo++
			line := strings.TrimRight(string(raw), "\r\n")
			if re.MatchString(line) {
				if len(results) >= maxRes {
					truncated = true
					return errGrepLimitReached
				}
				entry := fmt.Sprintf("%s:%d:%s", displayPath, lineNo, ai.TruncateRunes(line, grepMaxLineRunes))
				results = append(results, entry)
				emitData(onData, entry)
			}
			if errors.Is(rerr, io.EOF) {
				break
			}
		}
		return nil
	}

	st, statErr := root.Stat(targetRel)
	if statErr != nil {
		return "", fmt.Errorf("path does not exist: %s: %w", targetRel, statErr)
	}
	if !st.IsDir() {
		err = scanFile(filepath.FromSlash(targetRel), func() (fs.File, error) {
			return root.Open(targetRel)
		})
		if err != nil && !errors.Is(err, errGrepLimitReached) {
			return "", err
		}
	} else {
		searchRoot := root
		if targetRel != "." {
			opened, oerr := root.OpenRoot(targetRel)
			if oerr != nil {
				return "", oerr
			}
			defer opened.Close()
			searchRoot = opened
		}
		fsys := searchRoot.FS()
		walkErr := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, werr error) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if werr != nil {
				return nil
			}
			if d.IsDir() {
				if p != "." && shouldSkipDir(d.Name(), in.Glob) {
					return fs.SkipDir
				}
				return nil
			}
			if globPat != "" {
				ok, merr := doublestar.Match(globPat, p)
				if merr != nil || !ok {
					return nil
				}
			}
			relFromWD := p
			if targetRel != "." {
				relFromWD = path.Join(targetRel, p)
			}
			return scanFile(filepath.FromSlash(relFromWD), func() (fs.File, error) {
				return fsys.Open(p)
			})
		})
		if walkErr != nil && !errors.Is(walkErr, errGrepLimitReached) {
			return "", walkErr
		}
	}

	if len(results) == 0 {
		emitData(onData, "No matches found")
		return "No matches found", nil
	}
	if truncated {
		results = append(results, fmt.Sprintf("... (results truncated at %d matches)", maxRes))
	}
	return strings.Join(results, "\n"), nil
}

var errGrepLimitReached = errors.New("grep limit reached")
