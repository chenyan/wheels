package memory

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

const (
	// EntrypointName is the index filename inside the memory root (no frontmatter).
	EntrypointName = "MEMORY.md"
	// AgxDir is the hidden directory under the workdir.
	AgxDir = ".agx"
	// MemDirname is the subdirectory under .agx for memory files.
	MemDirname = "memory"
)

// MemRoot returns <Abs(workdir)>/.agx/memory/ with a trailing separator.
// workdir should be an absolute path; if relative, filepath.Abs is applied.
func MemRoot(workdir string) (string, error) {
	abs, err := filepath.Abs(workdir)
	if err != nil {
		return "", err
	}
	root := filepath.Join(abs, AgxDir, MemDirname)
	root = filepath.Clean(root)
	return root + string(filepath.Separator), nil
}

// MemRootClean returns the memory root without a trailing separator (for filepath.Join).
func MemRootClean(workdir string) (string, error) {
	r, err := MemRoot(workdir)
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(r, string(filepath.Separator)), nil
}

// MemEntrypoint returns the path to MEMORY.md inside the memory root.
func MemEntrypoint(workdir string) (string, error) {
	base, err := MemRootClean(workdir)
	if err != nil {
		return "", err
	}
	return filepath.Join(base, EntrypointName), nil
}

// DailyLogPath returns <memRoot>/logs/YYYY/MM/YYYY-MM-DD.md for the given date
// (future: KAIROS-style append-only logs; same shape as memdir getAutoMemDailyLogPath).
func DailyLogPath(workdir string, t time.Time) (string, error) {
	base, err := MemRootClean(workdir)
	if err != nil {
		return "", err
	}
	y := t.Year()
	m := int(t.Month())
	d := t.Day()
	yyyy := fmt.Sprintf("%d", y)
	mm := fmt.Sprintf("%02d", m)
	name := fmt.Sprintf("%d-%02d-%02d.md", y, m, d)
	return filepath.Join(base, "logs", yyyy, mm, name), nil
}
