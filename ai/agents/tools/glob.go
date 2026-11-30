package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/bmatcuk/doublestar/v4"
)

// GlobInput matches Cursor/Claude style Glob tools: pattern + optional path.
// Note: keep semantics aligned with TS reference in claude-code-main.
type GlobInput struct {
	Pattern string `json:"pattern" jsonschema_description:"The glob pattern to match files against."`
	Path    string `json:"path,omitempty" jsonschema_description:"The directory to search in. Omit to use the current workspace root."`
}

var GlobToolDef = Tool{
	Name: "glob",
	Description: "Find files by glob pattern (supports **). " +
		"Default: search under workspace root. Results are limited to 100 and sorted by modification time (newest first).",
	InputSchema: GenerateSchema[GlobInput](),
	Function:    Glob,
}

const (
	globMaxResults = 100
)

var defaultIgnoredDirs = map[string]bool{
	".git":         true,
	"node_modules": true,
}

type globMatch struct {
	path    string
	modTime time.Time
}

func normalizeGlobPattern(pat string) string {
	pat = strings.TrimSpace(pat)
	if pat == "" {
		return ""
	}
	if strings.HasPrefix(pat, "**/") {
		return pat
	}
	return "**/" + pat
}

func shouldSkipDir(dirName, rawPattern string) bool {
	if !defaultIgnoredDirs[dirName] {
		return false
	}
	return !strings.Contains(rawPattern, dirName)
}

func Glob(ctx context.Context, msg json.RawMessage, onData func(data string)) (string, error) {
	return defaultToolbox().Glob(ctx, msg, onData)
}

func (tb *Toolbox) Glob(ctx context.Context, msg json.RawMessage, onData func(data string)) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	in, err := ParseInput[GlobInput](msg)
	if err != nil {
		return "", err
	}
	pattern := normalizeGlobPattern(in.Pattern)
	if pattern == "" {
		return "", errors.New("pattern must be provided")
	}

	root, absWorkdir, err := openWorkdirRoot(tb.cfg.Workdir)
	if err != nil {
		return "", err
	}
	defer root.Close()

	subRel := "."
	if strings.TrimSpace(in.Path) != "" {
		subRel, err = resolveRelPathInRoot(absWorkdir, in.Path)
		if err != nil {
			return "", err
		}
	}

	searchRoot := root
	if subRel != "." {
		st, statErr := root.Stat(subRel)
		if statErr != nil {
			return "", fmt.Errorf("path does not exist: %s: %w", in.Path, statErr)
		}
		if !st.IsDir() {
			return "", fmt.Errorf("path is not a directory: %s", in.Path)
		}
		opened, openErr := root.OpenRoot(subRel)
		if openErr != nil {
			return "", openErr
		}
		defer opened.Close()
		searchRoot = opened
	}

	start := time.Now()
	emitData(onData, fmt.Sprintf("Glob(%s) in %s", in.Pattern, strings.TrimSpace(in.Path)))

	fsys := searchRoot.FS()
	slashPat := filepath.ToSlash(pattern)
	items := make([]globMatch, 0, 32)

	walkErr := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			// Skip unreadable entries (e.g. broken or escaping symlinks inside os.Root).
			if errors.Is(walkErr, os.ErrPermission) || errors.Is(walkErr, fs.ErrNotExist) || strings.Contains(walkErr.Error(), "escapes from parent") {
				return nil
			}
			return nil
		}
		if d.IsDir() {
			if p != "." && shouldSkipDir(d.Name(), in.Pattern) {
				return fs.SkipDir
			}
			return nil
		}
		matched, matchErr := doublestar.Match(slashPat, p)
		if matchErr != nil {
			return matchErr
		}
		if !matched {
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return nil
		}
		relFromWorkdir := p
		if subRel != "." {
			relFromWorkdir = path.Join(subRel, p)
		}
		items = append(items, globMatch{
			path:    filepath.FromSlash(relFromWorkdir),
			modTime: info.ModTime(),
		})
		return nil
	})
	if walkErr != nil {
		return "", walkErr
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].modTime.Equal(items[j].modTime) {
			return items[i].path < items[j].path
		}
		return items[i].modTime.After(items[j].modTime)
	})

	truncated := false
	if len(items) > globMaxResults {
		items = items[:globMaxResults]
		truncated = true
	}

	paths := make([]string, 0, len(items)+1)
	for _, it := range items {
		paths = append(paths, it.path)
	}
	if len(paths) == 0 {
		emitData(onData, "No files found")
		return "No files found", nil
	}
	if truncated {
		paths = append(paths, "(Results are truncated. Consider using a more specific path or pattern.)")
	}

	emitData(onData, fmt.Sprintf("Found %d files in %dms", len(items), time.Since(start).Milliseconds()))
	for _, p := range paths {
		emitData(onData, p)
	}
	return strings.Join(paths, "\n"), nil
}
