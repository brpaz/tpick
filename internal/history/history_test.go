package history_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/brpaz/tester/internal/history"
	"github.com/brpaz/tester/internal/runner"
)

func TestLastRunIsKeptPerProject(t *testing.T) {
	store := history.New(t.TempDir())
	run := history.Run{Label: "TestA", Targets: []history.Target{{Adapter: "go", Tests: []runner.Test{{Name: "TestA", Package: "p"}}}}}

	require.NoError(t, store.Save("/projects/one", run))

	got, ok, err := store.Last("/projects/one")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, run, got)

	_, ok, err = store.Last("/projects/two")
	require.NoError(t, err)
	assert.False(t, ok)
}
