package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	tea "charm.land/bubbletea/v2"

	"github.com/brpaz/tpick/internal/history"
	"github.com/brpaz/tpick/internal/runner"
)

type stubAdapter struct {
	runner.Adapter
	tests   []runner.Test
	results []runner.Result
	// ran records the selection of each run.
	ran *[][]runner.Test
}

func (s stubAdapter) Run(_ context.Context, _ string, tests []runner.Test) ([]runner.Result, error) {
	*s.ran = append(*s.ran, tests)
	return s.results, nil
}

func (s stubAdapter) Detect(string) bool { return true }

func (s stubAdapter) Discover(context.Context, string) ([]runner.Test, error) {
	return s.tests, nil
}

func TestQuitKey(t *testing.T) {
	_, cmd := newModel(context.Background(), Options{Root: "."}).Update(tea.KeyPressMsg{Code: 'q', Text: "q"})

	require.NotNil(t, cmd)
	assert.IsType(t, tea.QuitMsg{}, cmd())
}

func TestShowsDiscoveredTests(t *testing.T) {
	adapter := stubAdapter{tests: []runner.Test{{Name: "TestLogin", File: "auth/auth_test.go", Line: 12}}}
	var m tea.Model = newModel(context.Background(), Options{Root: ".", Adapters: []runner.Adapter{adapter}})
	m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	m, _ = m.Update(m.Init()())

	view := m.View()
	assert.True(t, view.AltScreen)
	assert.Contains(t, view.Content, "TestLogin")
	assert.Contains(t, view.Content, "auth/auth_test.go:12")
}

var sample = []runner.Test{
	{Name: "TestLogin", File: "auth/auth_test.go", Line: 12},
	{Name: "TestLogout", File: "auth/auth_test.go", Line: 30},
	{Name: "TestPay", File: "pay/pay_test.go", Line: 5},
}

func loaded(t *testing.T, adapter stubAdapter) tea.Model {
	t.Helper()
	var m tea.Model = newModel(context.Background(), Options{Root: ".", Adapters: []runner.Adapter{&adapter}})
	m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m, _ = m.Update(m.Init()())
	return m
}

// press sends a key and delivers the outcome of any run it starts.
func press(m tea.Model, k tea.KeyPressMsg) tea.Model {
	m, cmd := m.Update(k)
	for _, msg := range collect(cmd) {
		if done, ok := msg.(finishedMsg); ok {
			m, _ = m.Update(done)
		}
	}
	return m
}

func collect(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return []tea.Msg{msg}
	}
	var out []tea.Msg
	for _, c := range batch {
		out = append(out, collect(c)...)
	}
	return out
}

var (
	enter = tea.KeyPressMsg{Code: tea.KeyEnter}
	esc   = tea.KeyPressMsg{Code: tea.KeyEscape}
)

func char(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }

func TestRunKeysSelectTests(t *testing.T) {
	for name, tc := range map[string]struct {
		key  tea.KeyPressMsg
		want []runner.Test
	}{
		"enter runs the highlighted test": {enter, sample[:1]},
		"f runs its file":                 {char('f'), sample[:2]},
		"a runs everything":               {char('a'), nil},
	} {
		t.Run(name, func(t *testing.T) {
			var ran [][]runner.Test
			m := loaded(t, stubAdapter{tests: sample, ran: &ran})

			press(m, tc.key)

			assert.Equal(t, [][]runner.Test{tc.want}, ran)
		})
	}
}

func TestResultsViewShowsFailuresAndGoesBack(t *testing.T) {
	var ran [][]runner.Test
	m := loaded(t, stubAdapter{tests: sample, ran: &ran, results: []runner.Result{
		{Name: "TestLogout", Status: runner.StatusPass},
		{Name: "TestLogin", Status: runner.StatusFail, Output: "auth_test.go:14: bad password\n"},
	}})

	m = press(m, char('a'))

	content := m.View().Content
	assert.Contains(t, content, "1 passed")
	assert.Contains(t, content, "1 failed")
	assert.Contains(t, content, "bad password")
	assert.Less(t, strings.Index(content, "TestLogin"), strings.Index(content, "TestLogout"))

	m = press(m, char('r'))
	assert.Len(t, ran, 2)

	m = press(m, esc)
	assert.Contains(t, m.View().Content, "auth/auth_test.go:12")
}

func TestLateResultsAreIgnoredAfterLeaving(t *testing.T) {
	var ran [][]runner.Test
	m := loaded(t, stubAdapter{tests: sample, ran: &ran})

	m, _ = m.Update(enter)
	m, _ = m.Update(esc)
	m, _ = m.Update(finishedMsg{id: 1})

	assert.Contains(t, m.View().Content, "auth/auth_test.go:12")
}

func (s stubAdapter) Name() string { return "stub" }

// launch starts the picker with opts and completes any run it triggers.
func launch(opts Options) tea.Model {
	var m tea.Model = newModel(context.Background(), opts)
	m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m, cmd := m.Update(m.Init()())
	for _, msg := range collect(cmd) {
		if done, ok := msg.(finishedMsg); ok {
			m, _ = m.Update(done)
		}
	}
	return m
}

func TestFileAndLineRunOnStartup(t *testing.T) {
	for name, tc := range map[string]struct {
		file string
		line int
		want [][]runner.Test
	}{
		"whole file":           {"auth/auth_test.go", 0, [][]runner.Test{sample[:2]}},
		"line inside a test":   {"auth/auth_test.go", 35, [][]runner.Test{sample[1:2]}},
		"line above all tests": {"auth/auth_test.go", 3, [][]runner.Test{sample[:2]}},
		"file without tests":   {"auth/auth.go", 0, nil},
	} {
		t.Run(name, func(t *testing.T) {
			var ran [][]runner.Test

			launch(Options{Root: ".", Adapters: []runner.Adapter{stubAdapter{tests: sample, ran: &ran}}, File: tc.file, Line: tc.line})

			assert.Equal(t, tc.want, ran)
		})
	}
}

func TestLastRepeatsThePreviousRun(t *testing.T) {
	var ran [][]runner.Test
	opts := Options{
		Root:     ".",
		Adapters: []runner.Adapter{stubAdapter{tests: sample, ran: &ran}},
		History:  history.New(t.TempDir()),
	}
	press(launch(opts), enter)

	opts.Last = true
	launch(opts)

	assert.Equal(t, [][]runner.Test{sample[:1], sample[:1]}, ran)
}

type stubEditor struct{ opened *[]string }

func (s stubEditor) Command(file string, line int) (*exec.Cmd, error) {
	*s.opened = append(*s.opened, fmt.Sprintf("%s:%d", file, line))
	return exec.Command("true"), nil
}

func TestOpenFromPickerAndFailures(t *testing.T) {
	var ran [][]runner.Test
	var opened []string
	m := launch(Options{
		Root:   "/proj",
		Editor: stubEditor{&opened},
		Adapters: []runner.Adapter{stubAdapter{tests: sample, ran: &ran, results: []runner.Result{
			{Name: "TestLogin/bad_password", Status: runner.StatusFail, Output: "    auth_test.go:14: nope\n"},
			{Name: "TestPay", Status: runner.StatusFail, Output: "panic"},
		}}},
	})

	m, _ = m.Update(char('o'))
	m = press(m, char('a'))
	m, _ = m.Update(char('o'))
	m, _ = m.Update(char('n'))
	m.Update(char('o'))

	assert.Equal(t, []string{
		"/proj/auth/auth_test.go:12",
		"/proj/auth/auth_test.go:14",
		"/proj/pay/pay_test.go:5",
	}, opened)
}

func TestOpenPassesAnAbsolutePathToTheEditor(t *testing.T) {
	var ran [][]runner.Test
	var opened []string
	m := launch(Options{
		Root:     ".",
		Editor:   stubEditor{&opened},
		Adapters: []runner.Adapter{stubAdapter{tests: []runner.Test{{Name: "a", File: "+quit.test.ts", Line: 1}}, ran: &ran}},
	})

	m.Update(char('o'))

	wd, err := os.Getwd()
	require.NoError(t, err)
	assert.Equal(t, []string{filepath.Join(wd, "+quit.test.ts") + ":1"}, opened)
}

func TestLinePicksTheInnermostTest(t *testing.T) {
	tests := []runner.Test{
		{Name: "TestA", File: "a_test.go", Line: 5, End: 20},
		{Name: "TestA/one", File: "a_test.go", Line: 8, End: 8},
		{Name: "TestB", File: "a_test.go", Line: 30, End: 40},
	}
	for line, want := range map[int][]runner.Test{8: tests[1:2], 12: tests[:1], 25: tests} {
		var ran [][]runner.Test

		launch(Options{Root: ".", Adapters: []runner.Adapter{stubAdapter{tests: tests, ran: &ran}}, File: "a_test.go", Line: line})

		assert.Equal(t, [][]runner.Test{want}, ran, "line %d", line)
	}
}

type failingAdapter struct{ stubAdapter }

func (failingAdapter) Run(context.Context, string, []runner.Test) ([]runner.Result, error) {
	return nil, errors.New("runner broke")
}

func TestRunnerErrorsAndEmptyRunsDoNotPass(t *testing.T) {
	var ran [][]runner.Test
	for want, adapter := range map[string]runner.Adapter{
		"FAILED":   failingAdapter{stubAdapter{tests: sample}},
		"NO TESTS": stubAdapter{tests: sample, ran: &ran},
	} {
		m := press(launch(Options{Root: ".", Adapters: []runner.Adapter{adapter}}), char('a'))

		assert.Contains(t, m.View().Content, want)
		assert.NotContains(t, m.View().Content, "PASSED")
	}
}

type blockingAdapter struct {
	stubAdapter
	started chan struct{}
	stopped *atomic.Bool
}

func (b blockingAdapter) Run(ctx context.Context, _ string, _ []runner.Test) ([]runner.Result, error) {
	close(b.started)
	<-ctx.Done()
	b.stopped.Store(true)
	return nil, ctx.Err()
}

func TestShutdownWaitsForRunningTests(t *testing.T) {
	adapter := blockingAdapter{started: make(chan struct{}), stopped: &atomic.Bool{}}
	ctx, cancel := context.WithCancel(context.Background())
	m := newModel(ctx, Options{Root: ".", Adapters: []runner.Adapter{adapter}})
	m.adapters = []runner.Adapter{adapter}
	cmd, _ := m.runKey("a")
	go collect(cmd)
	<-adapter.started

	m.shutdown(cancel)

	assert.True(t, adapter.stopped.Load())
}
