//go:build unix

package vitest_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/brpaz/tpick/internal/runner"
	"github.com/brpaz/tpick/internal/runner/vitest"
)

// project creates a project whose "vitest" is a script printing canned output,
// with ROOT standing for the project directory.
func project(t *testing.T, list, report string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)

	write := func(name, content string, mode os.FileMode) {
		path := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(strings.ReplaceAll(content, "ROOT", root)), mode))
	}
	write("list.json", list, 0o600)
	write("report.json", report, 0o600)
	write("node_modules/.bin/vitest", `#!/bin/sh
echo "$@" > args
if [ "$1" = list ]; then echo "config loaded"; cat list.json; exit 0; fi
for a in "$@"; do case "$a" in --outputFile=*) cp report.json "${a#--outputFile=}";; esac; done
exit 1
`, 0o700)
	return root
}

func TestDiscover(t *testing.T) {
	root := project(t, "[\n{\"name\":\"math > adds\",\"file\":\"ROOT/src/a.test.ts\",\"location\":{\"line\":4}}\n]", "{}")

	tests, err := vitest.New().Discover(context.Background(), root)

	require.NoError(t, err)
	assert.Equal(t, []runner.Test{{Name: "math > adds", Package: "src/a.test.ts", File: "src/a.test.ts", Line: 4}}, tests)
}

const report = `{"testResults":[
 {"name":"ROOT/src/a.test.ts","status":"failed","message":"","assertionResults":[
  {"ancestorTitles":["math"],"title":"adds","status":"skipped","location":{"line":4}},
  {"ancestorTitles":["math"],"title":"fails","status":"failed","duration":3,"location":{"line":7},
   "failureMessages":["AssertionError: nope\n    at ROOT/src/a.test.ts:8:22\n    at file://ROOT/node_modules/vitest/run.js:1:1"]}
 ]},
 {"name":"ROOT/src/broken.test.ts","status":"failed","message":"Cannot find module './nope'","assertionResults":[]}
]}`

func TestRunReportsOnlyTheSelection(t *testing.T) {
	root := project(t, "[]", report)

	results, err := vitest.New().Run(context.Background(), root, []runner.Test{{File: "src/a.test.ts", Line: 7}})

	require.NoError(t, err)
	require.Len(t, results, 2)
	assert.Equal(t, "math > fails", results[0].Name)
	assert.Equal(t, runner.StatusFail, results[0].Status)
	assert.Equal(t, 8, results[0].Line)
	assert.NotContains(t, results[0].Output, "node_modules")
	assert.Contains(t, results[1].Output, "Cannot find module")

	args, err := os.ReadFile(filepath.Join(root, "args"))
	require.NoError(t, err)
	assert.Contains(t, string(args), "src/a.test.ts:7")
}

func TestRunFailingWithoutAFailedTest(t *testing.T) {
	root := project(t, "[]", `{"testResults":[{"name":"ROOT/a.test.ts","status":"passed","assertionResults":[{"title":"ok","status":"passed"}]}]}`)

	results, err := vitest.New().Run(context.Background(), root, nil)

	assert.ErrorContains(t, err, "vitest run")
	assert.Len(t, results, 1)
}

func TestMissingInstallation(t *testing.T) {
	_, err := vitest.New().Discover(context.Background(), t.TempDir())

	assert.ErrorContains(t, err, "not installed")
}

func TestDetect(t *testing.T) {
	root := t.TempDir()
	assert.False(t, vitest.New().Detect(root))

	require.NoError(t, os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"devDependencies":{"vitest":"^5"}}`), 0o600))

	assert.True(t, vitest.New().Detect(root))
}
