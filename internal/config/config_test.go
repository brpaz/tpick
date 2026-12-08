package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/brpaz/tester/internal/config"
)

func TestLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")

	c, err := config.Load(path)
	require.NoError(t, err)
	assert.Empty(t, c.Editor)

	require.NoError(t, os.WriteFile(path, []byte(`editor = "nvim +{line} {file}"`), 0o600))
	c, err = config.Load(path)
	require.NoError(t, err)
	assert.Equal(t, "nvim +{line} {file}", c.Editor)

	require.NoError(t, os.WriteFile(path, []byte("editor = "), 0o600))
	_, err = config.Load(path)
	assert.Error(t, err)
}
