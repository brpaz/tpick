// Package tui implements the interactive test picker.
package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/spinner"

	tea "charm.land/bubbletea/v2"

	"github.com/brpaz/tester/internal/runner"
)

type item struct {
	test    runner.Test
	adapter runner.Adapter
}

func (i item) Title() string       { return i.test.Name }
func (i item) Description() string { return fmt.Sprintf("%s:%d", i.test.File, i.test.Line) }
func (i item) FilterValue() string { return i.test.Name + " " + i.test.File }

type discoveredMsg struct {
	items []list.Item
	// adapters are the ones that apply to the project.
	adapters []runner.Adapter
	err      error
}

// Options configures the picker.
type Options struct {
	// Root is the project directory.
	Root     string
	Adapters []runner.Adapter
	// History is optional.
	History History
	// Editor is optional.
	Editor Editor

	// File runs the tests of a file on startup, or only the test at Line.
	File string
	Line int
	// Last reruns the previous selection on startup.
	Last bool
}

type model struct {
	ctx      context.Context
	opts     Options
	root     string
	list     list.Model
	discover tea.Cmd
	adapters []runner.Adapter
	// run is non-nil while the results view is open.
	run           *run
	runs          int
	width, height int
}

func newModel(ctx context.Context, opts Options) model {
	root, adapters := opts.Root, opts.Adapters
	l := list.New(nil, list.NewDefaultDelegate(), 0, 0)
	l.Title = "tester"
	l.SetStatusBarItemName("test", "tests")
	l.AdditionalShortHelpKeys = func() []key.Binding {
		return []key.Binding{
			key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "run")),
			key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "run file")),
			key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "run all")),
			key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "open")),
		}
	}

	return model{ctx: ctx, opts: opts, root: root, list: l, discover: func() tea.Msg {
		var msg discoveredMsg
		var errs []error
		for _, a := range adapters {
			if !a.Detect(root) {
				continue
			}
			msg.adapters = append(msg.adapters, a)
			tests, err := a.Discover(ctx, root)
			for _, t := range tests {
				msg.items = append(msg.items, item{test: t, adapter: a})
			}
			errs = append(errs, err)
		}
		msg.err = errors.Join(errs...)
		return msg
	}}
}

func (m model) Init() tea.Cmd { return m.discover }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.list.SetSize(msg.Width, msg.Height)
		if m.run != nil {
			m.run.resize(msg.Width, msg.Height)
		}
		return m, nil
	case discoveredMsg:
		m.adapters = msg.adapters
		cmd := m.list.SetItems(msg.items)
		if msg.err != nil {
			first, _, _ := strings.Cut(msg.err.Error(), "\n")
			cmd = tea.Batch(cmd, m.list.NewStatusMessage("discovery failed: "+first))
		}
		initial := m.startInitial()
		return m, tea.Batch(cmd, initial)
	case finishedMsg:
		// Results of a run that was cancelled or replaced are dropped.
		if m.run != nil && m.run.id == msg.id {
			m.run.finish(msg)
			m.run.failures = m.failureLocations(msg.results)
		}
		return m, nil
	case editorClosedMsg:
		if msg.err == nil {
			return m, nil
		}
		text := "editor: " + msg.err.Error()
		if m.run != nil {
			m.run.notice = text
			return m, nil
		}
		return m, m.list.NewStatusMessage(text)
	case spinner.TickMsg:
		if m.run != nil && !m.run.done {
			var cmd tea.Cmd
			m.run.spinner, cmd = m.run.spinner.Update(msg)
			return m, cmd
		}
	case tea.KeyPressMsg:
		if m.run != nil {
			return m.updateResults(msg)
		}
		if cmd, handled := m.runKey(msg.String()); handled {
			return m, cmd
		}
	}

	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

// runKey starts a run for the picker keys that trigger one.
func (m *model) runKey(k string) (tea.Cmd, bool) {
	// While typing a filter every key belongs to the list.
	if m.list.FilterState() == list.Filtering {
		return nil, false
	}
	selected, ok := m.list.SelectedItem().(item)

	switch {
	case k == "o" && ok:
		return m.open(location{selected.test.File, selected.test.Line}), true
	case k == "enter" && ok:
		return m.start(selected.test.Name, []target{{selected.adapter, []runner.Test{selected.test}}}), true
	case k == "f" && ok:
		var tests []runner.Test
		for _, li := range m.list.Items() {
			if i := li.(item); i.adapter == selected.adapter && i.test.File == selected.test.File {
				tests = append(tests, i.test)
			}
		}
		return m.start(selected.test.File, []target{{selected.adapter, tests}}), true
	case k == "a" && len(m.adapters) > 0:
		targets := make([]target, len(m.adapters))
		for i, a := range m.adapters {
			targets[i] = target{adapter: a}
		}
		return m.start("all tests", targets), true
	}
	return nil, false
}

func (m model) View() tea.View {
	content := m.list.View()
	if m.run != nil {
		content = m.run.view()
	}
	v := tea.NewView(content)
	v.AltScreen = true
	return v
}

// Run starts the picker and blocks until the user quits.
func Run(ctx context.Context, opts Options) error {
	_, err := tea.NewProgram(newModel(ctx, opts), tea.WithContext(ctx)).Run()
	return err
}
