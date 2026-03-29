package files

import (
	"errors"
	"path/filepath"
)

// SafePath 防止路径穿越
func SafePath(p string, dir string) (string, error) {
	absdir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	absp, err := filepath.Abs(filepath.Join(dir, p))
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(absdir, absp)
	if err != nil {
		return "", err
	}
	if !filepath.IsLocal(rel) {
		return "", errors.New("path is not in the directory")
	}
	return rel, nil
}
