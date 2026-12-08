package tui

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/brpaz/tpick/internal/runner"
)

// Editor builds the command that opens a file at a line.
type Editor interface {
	Command(file string, line int) (*exec.Cmd, error)
}

type location struct {
	// file is relative to the project root.
	file string
	line int
}

type editorClosedMsg struct{ err error }

var fileLine = regexp.MustCompile(`([^\s:]+\.\w+):(\d+)`)

// failureLocations finds where to look for each failure.
func (m model) failureLocations(results []runner.Result) []location {
	var found []location
	for _, r := range results {
		if r.Status != runner.StatusFail {
			continue
		}
		if loc, ok := m.locate(r); ok {
			found = append(found, loc)
		}
	}
	return found
}

// locate prefers the line the output points at over the test declaration.
func (m model) locate(r runner.Result) (location, bool) {
	if r.File != "" {
		return location{r.File, r.Line}, true
	}

	mentions := fileLine.FindAllStringSubmatch(r.Output, -1)
	top, _, _ := strings.Cut(r.Name, "/")

	for _, li := range m.list.Items() {
		t := li.(item).test
		if t.Package != r.Package || t.Name != top {
			continue
		}
		for _, s := range mentions {
			// Failure messages name the file without its directory.
			if filepath.Base(s[1]) == filepath.Base(t.File) {
				line, _ := strconv.Atoi(s[2])
				return location{t.File, line}, true
			}
		}
		return location{t.File, t.Line}, true
	}

	// Package failures, such as build errors, name paths relative to the root.
	for _, s := range mentions {
		file := filepath.Clean(s[1])
		if _, err := os.Stat(filepath.Join(m.root, file)); err == nil && filepath.IsLocal(file) {
			line, _ := strconv.Atoi(s[2])
			return location{file, line}, true
		}
	}
	return location{}, false
}

// open suspends the UI while the editor runs, which terminal editors need.
func (m *model) open(loc location) tea.Cmd {
	if m.opts.Editor == nil {
		return nil
	}
	// A relative name such as "+x.go" would be read by the editor as an option.
	file, err := filepath.Abs(filepath.Join(m.root, loc.file))
	if err != nil {
		return func() tea.Msg { return editorClosedMsg{err} }
	}
	cmd, err := m.opts.Editor.Command(file, loc.line)
	if err != nil {
		return func() tea.Msg { return editorClosedMsg{err} }
	}
	return tea.ExecProcess(cmd, func(err error) tea.Msg { return editorClosedMsg{err} })
}
