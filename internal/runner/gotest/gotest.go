// Package gotest is the runner adapter for "go test".
package gotest

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/brpaz/tester/internal/runner/proc"
)

// Adapter runs Go tests with the go toolchain found in PATH.
type Adapter struct{ args []string }

// New returns a Go test adapter. The args are added to every test run.
func New(args ...string) *Adapter { return &Adapter{args} }

// Name identifies the runner.
func (a *Adapter) Name() string { return "go" }

// Detect reports whether root is inside a Go module or workspace.
func (a *Adapter) Detect(root string) bool {
	dir, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	for {
		for _, marker := range []string{"go.mod", "go.work"} {
			if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
				return true
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}

func goCommand(ctx context.Context, dir string, args ...string) *exec.Cmd {
	return proc.Command(ctx, dir, "go", args...)
}
