// Package proc runs the external commands of the test runners.
package proc

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Command returns a command whose whole process tree stops when ctx is done.
func Command(ctx context.Context, dir, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	// Bounds the wait when a leftover child keeps the output pipes open.
	cmd.WaitDelay = 2 * time.Second
	killTree(cmd)
	return cmd
}

// Error adds the command's stderr to err.
func Error(name string, err error) error {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && len(exitErr.Stderr) > 0 {
		return fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(exitErr.Stderr)))
	}
	return fmt.Errorf("%s: %w", name, err)
}
