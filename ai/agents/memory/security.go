package memory

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// ErrPathTraversal indicates a path left the memory directory or used a forbidden pattern.
var ErrPathTraversal = errors.New("memory: path escapes memory root or is invalid")

// PathTraversalError wraps a specific reason (for logging without leaking paths in production if needed).
type PathTraversalError struct {
	Msg string
}

func (e *PathTraversalError) Error() string { return "memory: " + e.Msg }

func (e *PathTraversalError) Unwrap() error { return ErrPathTraversal }

func traversal(msg string) error {
	return &PathTraversalError{Msg: msg}
}

// IsUnderMemRoot reports whether absolutePath resolves under the memory root for workdir.
// Prefix uses the trailing separator on MemRoot to avoid "memory-evil" false positives.
func IsUnderMemRoot(workdir, absolutePath string) bool {
	memRoot, err := MemRoot(workdir)
	if err != nil {
		return false
	}
	p, err := filepath.Abs(absolutePath)
	if err != nil {
		return false
	}
	p = filepath.Clean(p)
	base := filepath.Clean(strings.TrimSuffix(memRoot, string(filepath.Separator)))
	if p == base {
		return true
	}
	rel, err := filepath.Rel(base, p)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func realMemRoot(workdir string) (string, error) {
	base, err := MemRootClean(workdir)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(base)
}

func isRealPathWithinMemRoot(realCandidate, realMemRoot string) bool {
	if realCandidate == realMemRoot {
		return true
	}
	sep := string(filepath.Separator)
	return strings.HasPrefix(realCandidate, realMemRoot+sep)
}

// evalDeepestExisting resolves symlinks on the deepest existing ancestor and rejoins
// a non-existing tail (same idea as memdir teamMemPaths realpathDeepestExisting).
func evalDeepestExisting(absolutePath string) (string, error) {
	absolutePath = filepath.Clean(absolutePath)
	var tail []string
	current := absolutePath
	for {
		parent := filepath.Dir(current)
		if parent == current {
			return absolutePath, traversal("cannot resolve path to existing ancestor")
		}
		realCurrent, err := filepath.EvalSymlinks(current)
		if err == nil {
			out := realCurrent
			for i := len(tail) - 1; i >= 0; i-- {
				out = filepath.Join(out, tail[i])
			}
			return filepath.Clean(out), nil
		}
		if errors.Is(err, fs.ErrNotExist) {
			if info, e2 := os.Lstat(current); e2 == nil && info.Mode()&fs.ModeSymlink != 0 {
				if _, e3 := filepath.EvalSymlinks(current); e3 != nil {
					return "", traversal(fmt.Sprintf("dangling symlink at %q", current))
				}
			}
		}
		var errno syscall.Errno
		if errors.As(err, &errno) && errno == syscall.ELOOP {
			return "", traversal("symlink loop")
		}
		if errors.Is(err, fs.ErrNotExist) || isENOTDIR(err) {
			tail = append(tail, filepath.Base(current))
			current = parent
			continue
		}
		return "", err
	}
}

func isENOTDIR(err error) bool {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return errno == syscall.ENOTDIR
	}
	return false
}

// ValidateMemWritePath ensures candidate is safe for writing under workdir/.agx/memory.
// Returns the cleaned absolute path on success.
func ValidateMemWritePath(workdir, candidate string) (string, error) {
	if strings.ContainsRune(candidate, '\x00') {
		return "", traversal("null byte in path")
	}
	resolvedPath, err := filepath.Abs(filepath.Clean(candidate))
	if err != nil {
		return "", err
	}
	if !IsUnderMemRoot(workdir, resolvedPath) {
		return "", traversal("path escapes memory directory")
	}
	realPath, err := evalDeepestExisting(resolvedPath)
	if err != nil {
		return "", err
	}
	rm, err := realMemRoot(workdir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			// No directory yet — string containment is enough.
			return resolvedPath, nil
		}
		return "", err
	}
	if !isRealPathWithinMemRoot(realPath, rm) {
		return "", traversal("path escapes memory directory via symlink")
	}
	return resolvedPath, nil
}

// sanitizeRelativeKey rejects traversal and injection in a relative key (POSIX-style).
func sanitizeRelativeKey(key string) error {
	if key == "" {
		return traversal("empty path key")
	}
	if strings.ContainsRune(key, '\x00') {
		return traversal("null byte in path key")
	}
	if strings.Contains(key, "\\") {
		return traversal("backslash in path key")
	}
	if filepath.IsAbs(key) || strings.HasPrefix(key, "/") {
		return traversal("absolute path key")
	}
	if strings.Contains(key, "..") {
		return traversal("parent segment in path key")
	}
	if strings.Contains(key, "%") {
		decoded, err := url.PathUnescape(key)
		if err == nil && decoded != key &&
			(strings.Contains(decoded, "..") || strings.Contains(decoded, "/")) {
			return traversal("URL-encoded traversal in path key")
		}
	}
	return nil
}

// ValidateMemKey joins a sanitized relative key to the memory root and validates containment.
func ValidateMemKey(workdir, relativeKey string) (string, error) {
	if err := sanitizeRelativeKey(relativeKey); err != nil {
		return "", err
	}
	base, err := MemRootClean(workdir)
	if err != nil {
		return "", err
	}
	fullPath := filepath.Join(base, filepath.FromSlash(relativeKey))
	resolvedPath, err := filepath.Abs(fullPath)
	if err != nil {
		return "", err
	}
	if !IsUnderMemRoot(workdir, resolvedPath) {
		return "", traversal("key escapes memory directory")
	}
	realPath, err := evalDeepestExisting(resolvedPath)
	if err != nil {
		return "", err
	}
	rm, err := realMemRoot(workdir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return resolvedPath, nil
		}
		return "", err
	}
	if !isRealPathWithinMemRoot(realPath, rm) {
		return "", traversal("key escapes memory directory via symlink")
	}
	return resolvedPath, nil
}
