package headless_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/brpaz/tpick/internal/headless"
	"github.com/brpaz/tpick/internal/history"
	"github.com/brpaz/tpick/internal/runner"
)

type stub struct {
	results []runner.Result
	err     error
	ran     [][]runner.Test
}

func (s *stub) Name() string       { return "stub" }
func (s *stub) Detect(string) bool { return true }
func (s *stub) Discover(context.Context, string) ([]runner.Test, error) {
	return []runner.Test{{Name: "TestA", File: "a_test.go", Line: 3}}, nil
}

func (s *stub) Run(_ context.Context, _ string, tests []runner.Test) ([]runner.Result, error) {
	s.ran = append(s.ran, tests)
	return s.results, s.err
}

func TestOutcome(t *testing.T) {
	for name, tc := range map[string]struct {
		adapter stub
		want    error
	}{
		"pass":         {stub{results: []runner.Result{{Name: "TestA", Status: runner.StatusPass}}}, nil},
		"failure":      {stub{results: []runner.Result{{Name: "TestA", Status: runner.StatusFail, Output: "boom"}}}, headless.ErrFailed},
		"runner error": {stub{err: errors.New("no toolchain")}, headless.ErrFailed},
		"nothing ran":  {stub{}, headless.ErrFailed},
	} {
		t.Run(name, func(t *testing.T) {
			var out strings.Builder

			rep, err := headless.Run(context.Background(), headless.Options{Root: ".", Adapters: []runner.Adapter{&tc.adapter}, Out: &out})

			assert.ErrorIs(t, err, tc.want)
			assert.Len(t, rep.Results, len(tc.adapter.results))
		})
	}
}

func TestSelectionAndLast(t *testing.T) {
	adapter := &stub{results: []runner.Result{{Name: "TestA", Status: runner.StatusPass}}}
	opts := headless.Options{
		Root: ".", Adapters: []runner.Adapter{adapter}, History: history.New(t.TempDir()),
		File: "a_test.go", Out: &strings.Builder{},
	}
	_, err := headless.Run(context.Background(), opts)
	require.NoError(t, err)

	opts.File, opts.Last = "", true
	_, err = headless.Run(context.Background(), opts)
	require.NoError(t, err)

	require.Len(t, adapter.ran, 2)
	assert.Equal(t, adapter.ran[0], adapter.ran[1])
	assert.Equal(t, "TestA", adapter.ran[1][0].Name)
}
