package pytest_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/brpaz/tester/internal/runner"
	"github.com/brpaz/tester/internal/runner/pytest"
)

const sample = `import pytest


class TestMath:
    def test_adds(self):
        assert 1 + 1 == 2

    def test_fails(self):
        print("printed")
        assert 1 == 2


@pytest.mark.parametrize("n", [1, 2])
def test_num(n):
    assert n


@pytest.mark.skip
def test_skipped():
    pass


@pytest.fixture
def broken():
    raise RuntimeError("fixture boom")


def test_setup_error(broken):
    pass
`

func project(t *testing.T, files map[string]string) string {
	t.Helper()
	if err := exec.Command("pytest", "--version").Run(); err != nil {
		t.Skip("no working pytest in PATH")
	}
	t.Setenv("VIRTUAL_ENV", "")
	root := t.TempDir()
	for name, content := range files {
		path := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}
	return root
}

func byName(results []runner.Result) map[string]runner.Result {
	out := map[string]runner.Result{}
	for _, r := range results {
		out[r.Name] = r
	}
	return out
}

func TestDiscover(t *testing.T) {
	root := project(t, map[string]string{"tests/test_a.py": sample})

	tests, err := pytest.New().Discover(context.Background(), root)

	require.NoError(t, err)
	var names []string
	for _, test := range tests {
		names = append(names, test.Name)
	}
	assert.Equal(t, []string{"TestMath::test_adds", "TestMath::test_fails", "test_num", "test_skipped", "test_setup_error"}, names)
	assert.Equal(t, filepath.Join("tests", "test_a.py"), tests[0].File)
	assert.Equal(t, 5, tests[0].Line)
}

func TestRunAll(t *testing.T) {
	root := project(t, map[string]string{"tests/test_a.py": sample})

	results, err := pytest.New().Run(context.Background(), root, nil)

	require.NoError(t, err)
	got := byName(results)
	assert.Len(t, results, 6)
	assert.Equal(t, runner.StatusPass, got["TestMath::test_adds"].Status)
	assert.Equal(t, runner.StatusSkip, got["test_skipped"].Status)
	assert.Equal(t, runner.StatusFail, got["TestMath::test_fails"].Status)
	assert.Equal(t, 10, got["TestMath::test_fails"].Line)
	assert.Contains(t, got["TestMath::test_fails"].Output, "printed")
	assert.Equal(t, runner.StatusFail, got["test_setup_error"].Status)
	assert.Contains(t, got["test_setup_error"].Output, "fixture boom")
}

func TestRunSelectionWithConfigAboveRoot(t *testing.T) {
	parent := project(t, map[string]string{"pytest.ini": "[pytest]\n", "sub/test_a.py": sample})

	results, err := pytest.New().Run(context.Background(), filepath.Join(parent, "sub"), []runner.Test{{Name: "test_num", File: "test_a.py"}})

	require.NoError(t, err)
	require.Len(t, results, 2)
	assert.Equal(t, "test_a.py", results[0].File)
}

func TestImportErrorIsAFileFailure(t *testing.T) {
	root := project(t, map[string]string{"test_broken.py": "import nope_module\n"})

	results, err := pytest.New().Run(context.Background(), root, nil)

	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Empty(t, results[0].Name)
	assert.Contains(t, results[0].Output, "nope_module")

	_, err = pytest.New().Discover(context.Background(), root)
	assert.ErrorContains(t, err, "nope_module")
}

func TestDetect(t *testing.T) {
	root := t.TempDir()
	assert.False(t, pytest.New().Detect(root))

	require.NoError(t, os.WriteFile(filepath.Join(root, "pyproject.toml"), []byte("[tool.pytest.ini_options]\n"), 0o600))

	assert.True(t, pytest.New().Detect(root))
}
