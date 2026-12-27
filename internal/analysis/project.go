package analysis

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// project returns the directory that a scope covers, or "" for every project.
func (m Machine) project(scope Scope) (string, error) {
	switch {
	case scope.Global:
		return "", nil
	case scope.Project == "":
		return gitRoot(realPath(m.WorkDir))
	}
	dir := scope.Project
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(m.WorkDir, dir)
	}
	info, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("open project: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("open project: %s is not a directory", dir)
	}
	return realPath(dir), nil
}

// gitRoot returns the git project containing dir, or "" if there is none.
func gitRoot(dir string) (string, error) {
	for {
		_, err := os.Stat(filepath.Join(dir, ".git"))
		if err == nil {
			return dir, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("find project: %w", err)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", nil
		}
		dir = parent
	}
}

func realPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return filepath.Clean(path)
}

func within(root, dir string) bool {
	rel, err := filepath.Rel(root, dir)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
