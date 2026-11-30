package tools

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const binaryProbeSize = 1024

// openWorkdirRoot opens workdir as an os.Root for kernel-enforced, symlink-safe file access.
func openWorkdirRoot(workdir string) (*os.Root, string, error) {
	if strings.TrimSpace(workdir) == "" {
		workdir = "."
	}
	absDir, err := filepath.Abs(workdir)
	if err != nil {
		return nil, "", err
	}
	root, err := os.OpenRoot(absDir)
	if err != nil {
		return nil, "", err
	}
	return root, absDir, nil
}

// resolveRelPathInRoot converts a user-supplied path (relative or absolute within absWorkdir)
// into a clean, slash-separated path relative to the os.Root. Rejects traversal outside absWorkdir.
func resolveRelPathInRoot(absWorkdir, userPath string) (string, error) {
	if strings.ContainsRune(userPath, '\x00') {
		return "", errors.New("path contains null byte")
	}
	p := strings.TrimSpace(userPath)
	if p == "" {
		return "", errors.New("path must be provided")
	}
	candidate := p
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(absWorkdir, candidate)
	}
	absCandidate, err := filepath.Abs(candidate)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(absWorkdir, absCandidate)
	if err != nil {
		return "", err
	}
	if rel != "." && !filepath.IsLocal(rel) {
		return "", errors.New("path is not in the directory")
	}
	return filepath.ToSlash(filepath.Clean(rel)), nil
}

// readRootTextLines reads 1-based inclusive line range [from, to] from relPath under root,
// rejecting directories and binary files, with no fixed per-line buffer limit.
func readRootTextLines(root *os.Root, relPath string, from, to int) ([]string, error) {
	f, err := root.Open(relPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("path is a directory: %s", relPath)
	}

	probe := make([]byte, binaryProbeSize)
	n, err := f.Read(probe)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if bytes.Contains(probe[:n], []byte{0}) {
		return nil, errors.New("file is binary")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}

	if from < 1 {
		from = 1
	}
	if to < from {
		return []string{}, nil
	}

	br := bufio.NewReaderSize(f, 64*1024)
	lines := []string{}
	lineNo := 0
	for {
		raw, rerr := br.ReadBytes('\n')
		if rerr != nil && !errors.Is(rerr, io.EOF) {
			return nil, rerr
		}
		if len(raw) == 0 && errors.Is(rerr, io.EOF) {
			break
		}
		lineNo++
		if lineNo >= from && lineNo <= to {
			trimmed := bytes.TrimSuffix(raw, []byte{'\n'})
			trimmed = bytes.TrimSuffix(trimmed, []byte{'\r'})
			lines = append(lines, string(trimmed))
		}
		if lineNo >= to || errors.Is(rerr, io.EOF) {
			break
		}
	}
	return lines, nil
}

// writeRootFileAtomic atomically writes data to relPath within root, creating parent dirs as needed.
func writeRootFileAtomic(root *os.Root, relPath string, data []byte, perm fs.FileMode) error {
	if relPath == "." || relPath == "" {
		return errors.New("cannot write to workspace root directory")
	}
	if linfo, lerr := root.Lstat(relPath); lerr == nil && linfo.Mode()&os.ModeSymlink != 0 {
		if _, serr := root.Stat(relPath); serr != nil {
			return fmt.Errorf("refusing to write through invalid or escaping symlink %q: %w", relPath, serr)
		}
	}
	dir := path.Dir(relPath)
	if dir != "." && dir != "" {
		if err := root.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if perm == 0 {
		perm = 0o644
	}
	var rnd [8]byte
	_, _ = rand.Read(rnd[:])
	tmpName := fmt.Sprintf(".tmp-%s", hex.EncodeToString(rnd[:]))
	tmpRel := tmpName
	if dir != "." && dir != "" {
		tmpRel = path.Join(dir, tmpName)
	}
	f, err := root.OpenFile(tmpRel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	cerr := f.Close()
	if werr != nil {
		_ = root.Remove(tmpRel)
		return werr
	}
	if cerr != nil {
		_ = root.Remove(tmpRel)
		return cerr
	}
	if err := root.Rename(tmpRel, relPath); err != nil {
		_ = root.Remove(tmpRel)
		return err
	}
	return nil
}
