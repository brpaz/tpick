package node_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/brpaz/tpick/internal/runner/node"
)

func install(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "node_modules", ".bin", "vitest")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	return path
}

func TestBinaryFindsHoistedPackagesOfTheRepository(t *testing.T) {
	repo := t.TempDir()
	project := filepath.Join(repo, "packages", "app")
	require.NoError(t, os.MkdirAll(project, 0o750))
	require.NoError(t, os.Mkdir(filepath.Join(repo, ".git"), 0o750))
	want := install(t, repo)

	got, err := node.Binary(project, "vitest")

	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestBinaryIgnoresPackagesOutsideTheProject(t *testing.T) {
	parent := t.TempDir()
	install(t, parent)
	repo := filepath.Join(parent, "repo")
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".git"), 0o750))
	plain := filepath.Join(parent, "plain")
	require.NoError(t, os.Mkdir(plain, 0o750))

	for _, root := range []string{repo, plain} {
		_, err := node.Binary(root, "vitest")
		assert.Error(t, err, root)
	}
}
