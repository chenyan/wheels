package memory

import (
	"os"
	"path/filepath"
)

// EnsureMemoryDir creates workdir/.agx/memory if missing (recursive, idempotent).
func EnsureMemoryDir(workdir string) error {
	root, err := MemRootClean(workdir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	ep, err := MemEntrypoint(workdir)
	if err != nil {
		return err
	}
	// Bootstrap MEMORY.md on first run; never overwrite existing user content.
	if _, err := os.Stat(ep); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	f, err := os.OpenFile(ep, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		// Another process may have created it concurrently; treat as success.
		if os.IsExist(err) {
			return nil
		}
		return err
	}
	return f.Close()
}

// EnsureAgxDir creates workdir/.agx (parent of memory); rarely needed alone.
func EnsureAgxDir(workdir string) error {
	abs, err := filepath.Abs(workdir)
	if err != nil {
		return err
	}
	return os.MkdirAll(filepath.Join(abs, AgxDir), 0o755)
}
