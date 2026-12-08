package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/brpaz/tester/internal/config"
)

func TestLoadProject(t *testing.T) {
	path := filepath.Join(t.TempDir(), config.ProjectFile)
	runners := []string{"go", "cargo"}
	load := func(content string) (config.Project, error) {
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		return config.LoadProject(path, runners)
	}

	p, err := config.LoadProject(path, runners)
	require.NoError(t, err)
	assert.Empty(t, p.Args)

	p, err = load("[args]\ngo = [\"-race\"]\n")
	require.NoError(t, err)
	assert.Equal(t, []string{"-race"}, p.Args["go"])

	_, err = load("[args]\ngoo = []\n")
	assert.ErrorContains(t, err, `unknown runner "goo"`)

	_, err = load("[arg]\ngo = []\n")
	assert.ErrorContains(t, err, "unknown key")
}
