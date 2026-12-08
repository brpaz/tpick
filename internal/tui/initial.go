package tui

import (
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/brpaz/tpick/internal/history"
	"github.com/brpaz/tpick/internal/runner"
)

// History stores the last run of a project.
type History interface {
	Save(root string, run history.Run) error
	Last(root string) (history.Run, bool, error)
}

// startInitial performs the run requested on the command line, if any. When it
// cannot, the picker stays open and says why.
func (m *model) startInitial() tea.Cmd {
	switch {
	case m.opts.Last:
		return m.startLast()
	case m.opts.File != "":
		return m.startFile(m.opts.File, m.opts.Line)
	}
	return nil
}

// startFile runs the tests of file. A positive line narrows the run to the
// innermost test around it, or, when ends are unknown, the one declared above.
func (m *model) startFile(file string, line int) tea.Cmd {
	want := resolve(file)

	var matches []item
	for _, li := range m.list.Items() {
		if i := li.(item); resolve(filepath.Join(m.root, i.test.File)) == want {
			matches = append(matches, i)
		}
	}
	if len(matches) == 0 {
		return m.list.NewStatusMessage("no tests in " + file)
	}

	var nearest *item
	for _, i := range matches {
		inside := i.test.Line <= line && (i.test.End == 0 || line <= i.test.End)
		if inside && (nearest == nil || i.test.Line > nearest.test.Line) {
			nearest = &i
		}
	}
	// A line outside every test means the whole file.
	if nearest != nil {
		return m.start(nearest.test.Name, []target{{nearest.adapter, []runner.Test{nearest.test}}})
	}

	tests := make([]runner.Test, len(matches))
	for n, i := range matches {
		tests[n] = i.test
	}
	return m.start(matches[0].test.File, []target{{matches[0].adapter, tests}})
}

func (m *model) startLast() tea.Cmd {
	if m.opts.History == nil {
		return nil
	}
	last, ok, err := m.opts.History.Last(m.root)
	if err != nil {
		return m.list.NewStatusMessage(err.Error())
	}

	var targets []target
	for _, t := range last.Targets {
		for _, a := range m.adapters {
			if a.Name() == t.Adapter {
				targets = append(targets, target{a, t.Tests})
			}
		}
	}
	if !ok || len(targets) == 0 {
		return m.list.NewStatusMessage("no previous run")
	}
	return m.start(last.Label, targets)
}

func (m *model) remember(label string, targets []target) {
	if m.opts.History == nil {
		return
	}
	run := history.Run{Label: label}
	for _, t := range targets {
		run.Targets = append(run.Targets, history.Target{Adapter: t.adapter.Name(), Tests: t.tests})
	}
	// Losing the history must not get in the way of running tests.
	if err := m.opts.History.Save(m.root, run); err != nil {
		m.list.NewStatusMessage("could not save run: " + err.Error())
	}
}

// resolve returns the canonical absolute form of path.
func resolve(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return path
}
