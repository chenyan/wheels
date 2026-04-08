package tools

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/chenyan/wheels/files"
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

type globMatch struct {
	path    string
	modTime time.Time
}

func normalizeGlobPattern(pat string) string {
	pat = strings.TrimSpace(pat)
	if pat == "" {
		return ""
	}
	// Match Cursor's behavior: patterns not starting with "**/" search recursively.
	// If user already supplied "**/" (or an absolute-ish prefix), keep as is.
	if strings.HasPrefix(pat, "**/") {
		return pat
	}
	return "**/" + pat
}

func Glob(msg json.RawMessage, onData func(data string)) (string, error) {
	in, err := ParseInput[GlobInput](msg)
	if err != nil {
		return "", err
	}
	pattern := normalizeGlobPattern(in.Pattern)
	if pattern == "" {
		return "", errors.New("pattern must be provided")
	}

	root := "."
	if strings.TrimSpace(in.Path) != "" {
		// Constrain to workspace (same safety model as read_file/edit_file/write_file).
		safe, err := files.SafePath(in.Path, Workdir)
		if err != nil {
			return "", err
		}
		root = safe
	}

	st, err := os.Stat(root)
	if err != nil {
		return "", fmt.Errorf("path does not exist: %s: %w", root, err)
	}
	if !st.IsDir() {
		return "", fmt.Errorf("path is not a directory: %s", root)
	}

	start := time.Now()
	onData(fmt.Sprintf("Glob(%s) in %s", in.Pattern, strings.TrimSpace(in.Path)))

	// doublestar/v4 requires an fs.FS root plus a slash-based pattern.
	// Returned matches are paths relative to root.
	matches, err := doublestar.Glob(os.DirFS(root), filepath.ToSlash(pattern))
	if err != nil {
		return "", err
	}

	items := make([]globMatch, 0, len(matches))
	for _, m := range matches {
		absPath := filepath.Join(root, filepath.FromSlash(m))
		info, statErr := os.Stat(absPath)
		if statErr != nil {
			continue
		}
		if info.IsDir() {
			continue
		}
		rel, relErr := filepath.Rel(Workdir, absPath)
		if relErr != nil {
			// Fall back to cleaned path; still useful for user.
			rel = filepath.Clean(absPath)
		}
		items = append(items, globMatch{path: rel, modTime: info.ModTime()})
	}

	sort.Slice(items, func(i, j int) bool {
		// newest first; tie-breaker: path asc for stability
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
		onData("No files found")
		return "No files found", nil
	}
	if truncated {
		paths = append(paths, "(Results are truncated. Consider using a more specific path or pattern.)")
	}

	onData(fmt.Sprintf("Found %d files in %dms", len(items), time.Since(start).Milliseconds()))
	for _, p := range paths {
		onData(p)
	}
	return strings.Join(paths, "\n"), nil
}
