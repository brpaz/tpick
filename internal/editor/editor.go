// Package editor builds the command that opens a file in the user's editor.
package editor

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Editor opens files according to a command template.
type Editor struct{ args []string }

// New returns the editor for template, a command line with {file} and {line}
// placeholders. Without a template the first non-empty fallback is used,
// typically $VISUAL and $EDITOR.
func New(template string, fallbacks ...string) Editor {
	if args := strings.Fields(template); len(args) > 0 {
		return Editor{args}
	}
	for _, f := range fallbacks {
		if args := strings.Fields(f); len(args) > 0 {
			return Editor{append(args, position(args[0])...)}
		}
	}
	return Editor{}
}

// position returns the arguments that open a file at a line in a known editor.
func position(program string) []string {
	switch filepath.Base(program) {
	case "vi", "vim", "nvim", "nano", "emacs", "emacsclient", "kak":
		return []string{"+{line}", "{file}"}
	case "zed", "zeditor", "hx", "helix", "subl":
		return []string{"{file}:{line}"}
	case "code", "codium":
		return []string{"--goto", "{file}:{line}"}
	}
	return []string{"{file}"}
}

// Command returns the command that opens file at line. No shell is involved, so
// paths need no quoting.
func (e Editor) Command(file string, line int) (*exec.Cmd, error) {
	if len(e.args) == 0 {
		return nil, errors.New("no editor: set one in the config file or $EDITOR")
	}
	r := strings.NewReplacer("{file}", file, "{line}", strconv.Itoa(max(line, 1)))
	args := make([]string, len(e.args))
	for i, a := range e.args {
		args[i] = r.Replace(a)
	}
	return exec.Command(args[0], args[1:]...), nil //nolint:gosec // the user chooses their editor
}
