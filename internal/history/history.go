// Package history remembers the last run of each project.
package history

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/brpaz/tester/internal/runner"
)

// Run is a selection of tests that was executed.
type Run struct {
	Label   string   `json:"label"`
	Targets []Target `json:"targets"`
}

// Target is the selection for one adapter. No tests means all of them.
type Target struct {
	Adapter string        `json:"adapter"`
	Tests   []runner.Test `json:"tests,omitempty"`
}

// Store keeps one file per project under a directory.
type Store struct{ dir string }

// New returns a store that writes to dir.
func New(dir string) *Store { return &Store{dir: dir} }

// Save records run as the last one of the project at root.
func (s *Store) Save(root string, run Run) error {
	path, err := s.path(root)
	if err != nil {
		return err
	}
	data, err := json.Marshal(run)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// Last returns the last run of the project at root, and false if there is none.
func (s *Store) Last(root string) (Run, bool, error) {
	var run Run
	path, err := s.path(root)
	if err != nil {
		return run, false, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return run, false, nil
	}
	if err != nil {
		return run, false, err
	}
	if err := json.Unmarshal(data, &run); err != nil {
		return run, false, fmt.Errorf("read %s: %w", path, err)
	}
	return run, true, nil
}

func (s *Store) path(root string) (string, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	return filepath.Join(s.dir, fmt.Sprintf("%x.json", sha256.Sum256([]byte(abs)))), nil
}
