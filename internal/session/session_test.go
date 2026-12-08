package session_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/brpaz/tpick/internal/runner"
	"github.com/brpaz/tpick/internal/session"
)

type named struct {
	runner.Adapter
	name string
}

func (n named) Name() string { return n.name }

func TestFilePrefersPlaywrightForSharedSpecs(t *testing.T) {
	spec := runner.Test{Name: "login", File: "e2e/login.spec.ts", Line: 3}
	found := []session.Found{
		{Test: spec, Adapter: named{name: "vitest"}},
		{Test: spec, Adapter: named{name: "playwright"}},
	}

	for _, line := range []int{0, 3} {
		plan, err := session.File(".", found, "e2e/login.spec.ts", line)

		require.NoError(t, err)
		require.Len(t, plan.Targets, 1)
		assert.Equal(t, "playwright", plan.Targets[0].Adapter.Name())
		assert.Equal(t, []runner.Test{spec}, plan.Targets[0].Tests)
	}
}
