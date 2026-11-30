package memory

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/goccy/go-yaml"
)

const (
	// MaxMemoryFiles caps scan results (newest first), aligned with memdir memoryScan.
	MaxMemoryFiles = 200
	// FrontmatterMaxLines limits how many lines we read from each file for YAML parsing.
	FrontmatterMaxLines = 30
)

// Header describes one topic memory file discovered under the memory root.
type Header struct {
	Filename    string // path relative to memory root
	FilePath    string // absolute path
	ModTime     time.Time
	Description string
	Type        MemoryType
}

// ScanMemoryFiles walks memRoot recursively, reads front matter from each .md file
// except any file named MEMORY.md, and returns up to MaxMemoryFiles headers newest-first.
func ScanMemoryFiles(memRoot string) ([]Header, error) {
	var files []string
	err := filepath.WalkDir(memRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if filepath.Ext(path) != ".md" {
			return nil
		}
		if filepath.Base(path) == EntrypointName {
			return nil
		}
		rel, err := filepath.Rel(memRoot, path)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}

	type scored struct {
		h Header
	}
	var list []scored
	for _, rel := range files {
		abs := filepath.Join(memRoot, filepath.FromSlash(rel))
		fi, err := os.Stat(abs)
		if err != nil {
			continue
		}
		prefix, err := readFirstLines(abs, FrontmatterMaxLines)
		if err != nil {
			continue
		}
		fm := parseFrontmatterPrefix(prefix)
		list = append(list, scored{
			h: Header{
				Filename:    rel,
				FilePath:    abs,
				ModTime:     fi.ModTime(),
				Description: fm.Description,
				Type:        ParseMemoryType(fm.Type),
			},
		})
	}

	sort.Slice(list, func(i, j int) bool {
		return list[i].h.ModTime.After(list[j].h.ModTime)
	})
	if len(list) > MaxMemoryFiles {
		list = list[:MaxMemoryFiles]
	}
	out := make([]Header, len(list))
	for i := range list {
		out[i] = list[i].h
	}
	return out, nil
}

func readFirstLines(path string, maxLines int) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	buf := make([]byte, 64*1024)
	sc.Buffer(buf, 1024*1024)
	var lines []string
	for sc.Scan() && len(lines) < maxLines {
		lines = append(lines, sc.Text())
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return strings.Join(lines, "\n"), nil
}

func parseFrontmatterPrefix(prefix string) MemoryFrontmatter {
	prefix = strings.TrimSpace(prefix)
	if !strings.HasPrefix(prefix, "---") {
		return MemoryFrontmatter{}
	}
	rest := strings.TrimPrefix(prefix, "---")
	rest = strings.TrimLeft(rest, "\n\r")
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return MemoryFrontmatter{}
	}
	meta := strings.TrimSpace(rest[:end])
	var fm MemoryFrontmatter
	_ = yaml.Unmarshal([]byte(meta), &fm)
	return fm
}

// FormatManifest renders headers as one line per file for relevance prompts.
func FormatManifest(memories []Header) string {
	var b strings.Builder
	for _, m := range memories {
		tag := ""
		if m.Type != "" {
			tag = "[" + string(m.Type) + "] "
		}
		ts := m.ModTime.UTC().Format(time.RFC3339)
		if m.Description != "" {
			b.WriteString("- ")
			b.WriteString(tag)
			b.WriteString(m.Filename)
			b.WriteString(" (")
			b.WriteString(ts)
			b.WriteString("): ")
			b.WriteString(m.Description)
		} else {
			b.WriteString("- ")
			b.WriteString(tag)
			b.WriteString(m.Filename)
			b.WriteString(" (")
			b.WriteString(ts)
			b.WriteString(")")
		}
		b.WriteByte('\n')
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// ScanMemoryFilesForWorkdir runs ScanMemoryFiles on workdir/.agx/memory when that directory exists.
func ScanMemoryFilesForWorkdir(workdir string) ([]Header, error) {
	root, err := MemRootClean(workdir)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	if !st.IsDir() {
		return nil, nil
	}
	return ScanMemoryFiles(root)
}
