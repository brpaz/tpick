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
// directory. It is never downloaded.
func Binary(root, name string) (string, error) {
	for dir := root; ; dir = filepath.Dir(dir) {
		path := filepath.Join(dir, "node_modules", ".bin", name)
		if _, err := os.Stat(path); err == nil {
			return path, nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		if dir == filepath.Dir(dir) {
			return "", fmt.Errorf("%s is not installed: install the project dependencies", name)
		}
	}
}
