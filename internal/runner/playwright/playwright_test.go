//go:build unix

package playwright_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/brpaz/tpick/internal/runner"
	"github.com/brpaz/tpick/internal/runner/playwright"
)

// project creates a project whose "playwright" is a script writing a canned
// report, with ROOT standing for the project directory.
func project(t *testing.T, report string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(root, "node_modules", ".bin"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "report.json"), []byte(strings.ReplaceAll(report, "ROOT", root)), 0o600))
	script := "#!/bin/sh\necho \"$@\" > args\ncp report.json \"$PLAYWRIGHT_JSON_OUTPUT_FILE\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(root, "node_modules", ".bin", "playwright"), []byte(script), 0o700))
	return root
}

const report = `{"config":{"rootDir":"ROOT/e2e"},"errors":[],"suites":[
 {"title":"a.spec.ts","specs":[],"suites":[{"title":"math","specs":[
  {"title":"fails","file":"a.spec.ts","line":5,"tests":[
   {"projectName":"chromium","status":"unexpected","results":[{"duration":5,
     "errors":[{"message":"\u001b[31mError\u001b[39m: nope","location":{"file":"ROOT/e2e/a.spec.ts","line":7}}],
     "stdout":[{"text":"printed\n"}]}]},
   {"projectName":"firefox","status":"expected","results":[{"duration":4}]}
  ]}
 ]}]}
]}`

func TestDiscoverListsEachSpecOnce(t *testing.T) {
	root := project(t, report)

	tests, err := playwright.New().Discover(context.Background(), root)

	require.NoError(t, err)
	file := filepath.Join("e2e", "a.spec.ts")
	assert.Equal(t, []runner.Test{{Name: "math > fails", Package: file, File: file, Line: 5}}, tests)
}

func TestRunReportsEachProject(t *testing.T) {
	root := project(t, report)

	results, err := playwright.New("--headed").Run(context.Background(), root, []runner.Test{{Name: "math > fails", File: "e2e/a.spec.ts", Line: 2}})

	require.NoError(t, err)
	require.Len(t, results, 2)
	assert.Equal(t, "e2e/a.spec.ts [chromium]", results[0].Package)
	assert.Equal(t, runner.StatusFail, results[0].Status)
	assert.Equal(t, "Error: nope\nprinted\n", results[0].Output)
	assert.Equal(t, 7, results[0].Line)
	assert.Equal(t, runner.StatusPass, results[1].Status)

	args, err := os.ReadFile(filepath.Join(root, "args"))
	require.NoError(t, err)
	// The line is the current one, and the filter names this file only.
	assert.Contains(t, string(args), "--headed ^"+regexp.QuoteMeta(filepath.Join(root, "e2e", "a.spec.ts"))+":5")
}

func TestLoadErrors(t *testing.T) {
	root := project(t, `{"config":{"rootDir":"ROOT"},"suites":[],"errors":[{"message":"Cannot find module","location":{"file":"ROOT/b.spec.ts","line":1}}]}`)

	_, err := playwright.New().Discover(context.Background(), root)
	assert.ErrorContains(t, err, "Cannot find module")

	results, err := playwright.New().Run(context.Background(), root, nil)
	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Equal(t, "b.spec.ts", results[0].File)
}

func TestDetect(t *testing.T) {
	root := t.TempDir()
	assert.False(t, playwright.New().Detect(root))

	require.NoError(t, os.WriteFile(filepath.Join(root, "playwright.config.ts"), nil, 0o600))

	assert.True(t, playwright.New().Detect(root))
}
