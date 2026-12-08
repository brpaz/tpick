package runner_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/brpaz/tpick/internal/runner"
)

func TestRelocate(t *testing.T) {
	test := func(name string, line int) runner.Test { return runner.Test{Name: name, File: "a.ts", Line: line} }
	current := []runner.Test{test("a", 9), test("b", 12), test("b", 40)}

	got, err := runner.Relocate([]runner.Test{test("a", 4), test("b", 38)}, current, false)
	require.NoError(t, err)
	assert.Equal(t, []runner.Test{test("a", 9), test("b", 40)}, got)

	_, err = runner.Relocate([]runner.Test{test("gone", 4)}, current, false)
	assert.ErrorContains(t, err, "gone")

	got, err = runner.Relocate([]runner.Test{test("gone", 4)}, nil, true)
	require.NoError(t, err)
	assert.Equal(t, []runner.Test{test("gone", 4)}, got)
}
