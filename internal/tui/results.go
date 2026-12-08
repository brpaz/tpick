package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/viewport"
	"charm.land/lipgloss/v2"

	tea "charm.land/bubbletea/v2"

	"github.com/brpaz/tpick/internal/runner"
	"github.com/brpaz/tpick/internal/session"
)

var (
	titleStyle = lipgloss.NewStyle().Bold(true)
	passStyle  = lipgloss.NewStyle().Foreground(lipgloss.Green)
	failStyle  = lipgloss.NewStyle().Foreground(lipgloss.Red)
	skipStyle  = lipgloss.NewStyle().Foreground(lipgloss.Yellow)
	faintStyle = lipgloss.NewStyle().Faint(true)
)

type finishedMsg struct {
	id      int
	results []runner.Result
	err     error
}

type run struct {
	id      int
	label   string
	targets []session.Target
	cancel  context.CancelFunc
	done    bool
	summary string
	spinner spinner.Model
	body    viewport.Model
	// failures are the places "o" can open, current being the next one.
	failures []location
	current  int
	notice   string
}

// start opens the results view and returns the command that runs the targets.
func (m *model) start(label string, targets []session.Target) tea.Cmd {
	ctx, cancel := context.WithCancel(m.ctx)
	m.runs++
	m.run = &run{
		id:      m.runs,
		label:   label,
		targets: targets,
		cancel:  cancel,
		spinner: spinner.New(),
		body:    viewport.New(),
	}
	m.run.body.SoftWrap = true
	m.run.resize(m.width, m.height)
	// Losing the history must not get in the way of running tests.
	if err := session.Remember(m.root, m.opts.History, session.Plan{Label: label, Targets: targets}); err != nil {
		m.run.notice = "could not save run: " + err.Error()
	}

	id, root, busy := m.runs, m.root, m.busy
	return tea.Batch(m.run.spinner.Tick, func() tea.Msg {
		busy.RLock()
		defer busy.RUnlock()
		msg := finishedMsg{id: id}
		var errs []error
		for _, t := range targets {
			results, err := t.Adapter.Run(ctx, root, t.Tests)
			msg.results = append(msg.results, results...)
			errs = append(errs, err)
		}
		msg.err = errors.Join(errs...)
		return msg
	})
}

func (m model) updateResults(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		m.run.cancel()
		return m, tea.Quit
	case "esc":
		m.run.cancel()
		m.run = nil
		return m, nil
	case "o":
		if len(m.run.failures) > 0 {
			return m, m.open(m.run.failures[m.run.current])
		}
		return m, nil
	case "n":
		if len(m.run.failures) > 0 {
			m.run.current = (m.run.current + 1) % len(m.run.failures)
		}
		return m, nil
	case "r":
		m.run.cancel()
		cmd := m.start(m.run.label, m.run.targets)
		return m, cmd
	}

	var cmd tea.Cmd
	m.run.body, cmd = m.run.body.Update(msg)
	return m, cmd
}

func (r *run) resize(width, height int) {
	r.body.SetWidth(width)
	// The header and the footer take two lines each.
	r.body.SetHeight(max(height-4, 0))
}

func (r *run) finish(msg finishedMsg) {
	r.done = true
	r.cancel()
	r.summary = summarize(msg.results, msg.err)
	r.body.SetContent(report(msg.results, msg.err))
}

func (r *run) view() string {
	status := r.summary
	if !r.done {
		status = r.spinner.View() + " running"
	}
	hint := r.notice
	if hint == "" && len(r.failures) > 0 {
		loc := r.failures[r.current]
		hint = fmt.Sprintf("o open %s:%d (%d/%d, n next)", loc.file, loc.line, r.current+1, len(r.failures))
	}
	return titleStyle.Render(r.label) + "\n" + status + "\n" + r.body.View() +
		"\n" + hint + "\n" + faintStyle.Render("↑/↓ scroll • r rerun • esc back • q quit")
}

func summarize(results []runner.Result, err error) string {
	counts := map[runner.Status]int{}
	var total time.Duration
	for _, r := range results {
		counts[r.Status]++
		if !r.Subtest {
			total += r.Duration
		}
	}
	verdict := passStyle.Bold(true).Render("PASSED")
	switch {
	case err != nil || counts[runner.StatusFail] > 0:
		verdict = badgeStyle.Render("FAILED")
	case len(results) == 0:
		verdict = skipStyle.Bold(true).Render("NO TESTS")
	}
	return strings.Join([]string{
		verdict,
		passStyle.Render(fmt.Sprintf("%d passed", counts[runner.StatusPass])),
		failStyle.Render(fmt.Sprintf("%d failed", counts[runner.StatusFail])),
		skipStyle.Render(fmt.Sprintf("%d skipped", counts[runner.StatusSkip])),
		faintStyle.Render(total.Round(time.Millisecond).String()),
	}, "  ")
}

// report lists failures first, with their output, so they are visible without
// scrolling.
func report(results []runner.Result, err error) string {
	var b strings.Builder
	if err != nil {
		b.WriteString(failStyle.Render(err.Error()) + "\n\n")
	} else if len(results) == 0 {
		b.WriteString("No tests ran.\n")
	}

	order := []runner.Status{runner.StatusFail, runner.StatusSkip, runner.StatusPass}
	sorted := slices.Clone(results)
	slices.SortStableFunc(sorted, func(x, y runner.Result) int {
		return slices.Index(order, x.Status) - slices.Index(order, y.Status)
	})

	for _, r := range sorted {
		name := r.Name
		if name == "" {
			name = "package failed"
		}

		// Passing tests are dimmed so that failures stand out.
		switch r.Status {
		case runner.StatusFail:
			fmt.Fprintf(&b, "%s %s %s\n%s\n", badgeStyle.Render("FAIL"), errorStyle.Render(name),
				faintStyle.Render(r.Package), highlight(r.Output))
		case runner.StatusSkip:
			fmt.Fprintf(&b, "%s %s %s\n", skipStyle.Render("-"), skipStyle.Render(name), faintStyle.Render(r.Package))
		case runner.StatusPass:
			fmt.Fprintf(&b, "%s %s %s\n", passStyle.Render("✓"), name, faintStyle.Render(r.Package))
		}
	}
	return b.String()
}
