package memory

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	DreamLockFileName       = ".consolidate-lock"
	dreamActiveLockFileName = ".consolidate-lock.active"
	dreamLockStaleFor       = 1 * time.Hour
)

func dreamLockPath(workdir string) (string, error) {
	root, err := MemRootClean(workdir)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, DreamLockFileName), nil
}

func dreamActiveLockPath(workdir string) (string, error) {
	root, err := MemRootClean(workdir)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, dreamActiveLockFileName), nil
}

func ReadLastConsolidatedAt(workdir string) (time.Time, error) {
	p, err := dreamLockPath(workdir)
	if err != nil {
		return time.Time{}, err
	}
	st, err := os.Stat(p)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return time.Time{}, nil
		}
		return time.Time{}, err
	}
	return st.ModTime(), nil
}

// TryAcquireConsolidationLock atomically acquires the consolidation lock using O_CREATE|O_EXCL,
// reclaiming stale locks left by crashed processes.
func TryAcquireConsolidationLock(workdir string, now time.Time) (prior time.Time, acquired bool, err error) {
	p, err := dreamLockPath(workdir)
	if err != nil {
		return time.Time{}, false, err
	}
	activePath, err := dreamActiveLockPath(workdir)
	if err != nil {
		return time.Time{}, false, err
	}
	root, err := MemRootClean(workdir)
	if err != nil {
		return time.Time{}, false, err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return time.Time{}, false, err
	}

	if st, sErr := os.Stat(p); sErr == nil {
		prior = st.ModTime()
	} else if !errors.Is(sErr, fs.ErrNotExist) {
		return time.Time{}, false, sErr
	}

	// Attempt atomic exclusive creation twice (second attempt after reclaiming a stale lock).
	for attempt := 0; attempt < 2; attempt++ {
		f, oerr := os.OpenFile(activePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if oerr == nil {
			_, werr := f.WriteString(strconv.Itoa(os.Getpid()))
			cerr := f.Close()
			if werr != nil || cerr != nil {
				_ = os.Remove(activePath)
				if werr != nil {
					return prior, false, werr
				}
				return prior, false, cerr
			}
			// Record consolidation attempt timestamp on the stamp file.
			if err := os.WriteFile(p, []byte(""), 0o600); err != nil {
				_ = os.Remove(activePath)
				return prior, false, err
			}
			return prior, true, nil
		}
		if !errors.Is(oerr, fs.ErrExist) {
			return prior, false, oerr
		}

		// Lock already exists: check whether its owner is still alive and within stale window.
		st, sErr := os.Stat(activePath)
		if sErr != nil {
			if errors.Is(sErr, fs.ErrNotExist) {
				continue
			}
			return prior, false, sErr
		}
		body, _ := os.ReadFile(activePath)
		pid := parsePID(string(body))
		if now.Sub(st.ModTime()) < dreamLockStaleFor && pid > 0 && isProcessRunning(pid) {
			return prior, false, nil
		}
		// Stale lock: reclaim and retry once.
		_ = os.Remove(activePath)
	}
	return prior, false, nil
}

// ReleaseConsolidationLock marks consolidation complete at completedAt and releases the active lock.
func ReleaseConsolidationLock(workdir string, completedAt time.Time) error {
	p, err := dreamLockPath(workdir)
	if err != nil {
		return err
	}
	activePath, err := dreamActiveLockPath(workdir)
	if err != nil {
		return err
	}
	if err := os.WriteFile(p, []byte(""), 0o600); err != nil {
		_ = os.Remove(activePath)
		return err
	}
	if !completedAt.IsZero() {
		_ = os.Chtimes(p, completedAt, completedAt)
	}
	if err := os.Remove(activePath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func RollbackConsolidationLock(workdir string, prior time.Time) error {
	p, err := dreamLockPath(workdir)
	if err != nil {
		return err
	}
	if activePath, aerr := dreamActiveLockPath(workdir); aerr == nil {
		_ = os.Remove(activePath)
	}
	if prior.IsZero() {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.WriteFile(p, []byte(""), 0o600); err != nil {
		return err
	}
	return os.Chtimes(p, prior, prior)
}

func ListSessionsTouchedSince(workdir string, since time.Time) ([]string, error) {
	sessDir := filepath.Join(workdir, AgxDir, "session")
	ents, err := os.ReadDir(sessDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	out := make([]string, 0, len(ents))
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if info.ModTime().After(since) {
			id := strings.TrimSuffix(name, ".jsonl")
			if i := strings.LastIndex(id, "_"); i >= 0 && i+1 < len(id) {
				id = id[i+1:]
			}
			out = append(out, id)
		}
	}
	return out, nil
}

func parsePID(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}
