//go:build unix

package proc_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/brpaz/tpick/internal/runner/proc"
)

func TestLeftoverChildrenDoNotFailACommand(t *testing.T) {
	for _, run := range []func() ([]byte, error){
		func() ([]byte, error) {
			return proc.Output(proc.Command(context.Background(), ".", "sh", "-c", "sleep 5 & echo done"))
		},
		func() ([]byte, error) {
			return proc.CombinedOutput(proc.Command(context.Background(), ".", "sh", "-c", "sleep 5 & echo done"))
		},
	} {
		out, err := run()

		require.NoError(t, err)
		assert.Equal(t, "done\n", string(out))
	}
}
