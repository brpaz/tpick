// Package node locates the tools of a Node.js project.
package node

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Binary looks for an installed package binary, which may be hoisted to a parent
// directory of the same repository. It is never downloaded.
func Binary(root, name string) (string, error) {
	top := repository(root)
	for dir := root; ; dir = filepath.Dir(dir) {
		path := filepath.Join(dir, "node_modules", ".bin", name)
		if _, err := os.Stat(path); err == nil {
			return path, nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		if dir == top || dir == filepath.Dir(dir) {
			return "", fmt.Errorf("%s is not installed: install the project dependencies", name)
		}
	}
}

// repository returns the closest directory holding ".git", or root when there is
// none. Binaries above it may belong to someone else, so they are not run.
func repository(root string) string {
	for dir := root; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		if dir == filepath.Dir(dir) {
			return root
		}
	}
}
