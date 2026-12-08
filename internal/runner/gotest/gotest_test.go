package gotest_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/brpaz/tester/internal/runner"
	"github.com/brpaz/tester/internal/runner/gotest"
)

func writeModule(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	files["go.mod"] = "module example.com/sample\n\ngo 1.22\n"
	for name, content := range files {
		path := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}
	return dir
}

const sampleTests = `package a

import (
	"fmt"
	"testing"
)

func TestMain(m *testing.M) { m.Run() }
func TestOK(t *testing.T) { t.Run("sub case", func(t *testing.T) {}) }
func TestOKToo(t *testing.T) {}
func TestBad(t *testing.T) { t.Error("boom") }
func TestSkipped(t *testing.T) { t.Skip() }
func FuzzThing(f *testing.F) { f.Fuzz(func(t *testing.T, s string) {}) }
func BenchmarkThing(b *testing.B) {}

func Example_run() {
	fmt.Println("hi")
	// Output: hi
}

func Example_silent() {}
`

func names(tests []runner.Test) []string {
	var out []string
	for _, t := range tests {
		out = append(out, t.Name)
	}
	return out
}

func statuses(results []runner.Result) map[string]runner.Status {
	out := map[string]runner.Status{}
	for _, r := range results {
		out[r.Package+" "+r.Name] = r.Status
	}
	return out
}

func TestDiscover(t *testing.T) {
	root := writeModule(t, map[string]string{
		"a/a_test.go":        sampleTests,
		"a/tagged_test.go":   "//go:build never\n\npackage a\n\nimport \"testing\"\n\nfunc TestTagged(t *testing.T) {}\n",
		"a/external_test.go": "package a_test\n\nimport \"testing\"\n\nfunc TestExternal(t *testing.T) {}\n",
		"c/c_test.go":        "package c\n\nimport \"testing\"\n\nfunc Testify(t *testing.T) {}\nfunc TestHelper(name string) {}\n",
	})

	tests, err := gotest.New().Discover(context.Background(), root)

	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"TestOK", "TestOKToo", "TestBad", "TestSkipped", "FuzzThing", "Example_run", "TestExternal"}, names(tests))
	assert.Equal(t, runner.Test{Name: "TestOK", Package: "example.com/sample/a", File: filepath.Join("a", "a_test.go"), Line: 9}, tests[0])
}

func TestDiscoverKeepsReadableFilesOnSyntaxError(t *testing.T) {
	root := writeModule(t, map[string]string{
		"a/a_test.go": sampleTests,
		"b/b_test.go": "package b\n\nfunc {",
	})

	tests, err := gotest.New().Discover(context.Background(), root)

	require.Error(t, err)
	assert.Contains(t, names(tests), "TestOK")
}

func TestRunSelectionIsScopedToItsPackage(t *testing.T) {
	root := writeModule(t, map[string]string{
		"a/a_test.go": sampleTests,
		"b/b_test.go": "package b\n\nimport \"testing\"\n\nfunc TestOK(t *testing.T) {}\n",
	})

	results, err := gotest.New().Run(context.Background(), root, []runner.Test{
		{Name: "TestOK", Package: "example.com/sample/a"},
	})

	require.NoError(t, err)
	assert.Equal(t, map[string]runner.Status{
		"example.com/sample/a TestOK":          runner.StatusPass,
		"example.com/sample/a TestOK/sub_case": runner.StatusPass,
	}, statuses(results))
}

func TestRunAllReportsFailuresAndBuildErrors(t *testing.T) {
	root := writeModule(t, map[string]string{
		"a/a_test.go": sampleTests,
		"b/b_test.go": "package b\n\nimport \"testing\"\n\nfunc TestBroken(t *testing.T) { undefined() }\n",
	})

	results, err := gotest.New().Run(context.Background(), root, nil)

	require.NoError(t, err)
	got := statuses(results)
	assert.Equal(t, runner.StatusFail, got["example.com/sample/a TestBad"])
	assert.Equal(t, runner.StatusSkip, got["example.com/sample/a TestSkipped"])
	assert.Equal(t, runner.StatusFail, got["example.com/sample/b "])
	assert.NotContains(t, got, "example.com/sample/a ")

	for _, r := range results {
		switch r.Name {
		case "TestBad":
			assert.Contains(t, r.Output, "boom")
		case "":
			assert.Contains(t, r.Output, "undefined")
		}
	}
}

func TestRunReportsCommandFailure(t *testing.T) {
	_, err := gotest.New().Run(context.Background(), filepath.Join(t.TempDir(), "missing"), nil)

	assert.Error(t, err)
}

func TestDetect(t *testing.T) {
	root := writeModule(t, map[string]string{"a/a.go": "package a\n"})

	assert.True(t, gotest.New().Detect(filepath.Join(root, "a")))
	assert.False(t, gotest.New().Detect(t.TempDir()))
}

func TestRunStopsWhenCancelled(t *testing.T) {
	root := writeModule(t, map[string]string{
		"a/a_test.go": "package a\n\nimport (\n\t\"os\"\n\t\"testing\"\n\t\"time\"\n)\n\nfunc TestSlow(t *testing.T) {\n\t_ = os.WriteFile(\"started\", nil, 0o600)\n\ttime.Sleep(time.Minute)\n}\n",
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := gotest.New().Run(ctx, root, nil)
		done <- err
	}()
	require.Eventually(t, func() bool {
		_, err := os.Stat(filepath.Join(root, "a", "started"))
		return err == nil
	}, 30*time.Second, 10*time.Millisecond)

	cancel()

	select {
	case err := <-done:
		assert.ErrorIs(t, err, context.Canceled)
	case <-time.After(10 * time.Second):
		t.Fatal("run did not stop")
	}
}

func TestExtraArgsApplyToDiscoveryAndRuns(t *testing.T) {
	root := writeModule(t, map[string]string{
		"a/a_test.go": "//go:build integration\n\npackage a\n\nimport \"testing\"\n\nfunc TestTagged(t *testing.T) {}\n",
	})
	adapter := gotest.New("-tags", "integration")

	tests, err := adapter.Discover(context.Background(), root)
	require.NoError(t, err)
	require.Equal(t, []string{"TestTagged"}, names(tests))

	results, err := adapter.Run(context.Background(), root, tests)
	require.NoError(t, err)
	assert.Equal(t, map[string]runner.Status{"example.com/sample/a TestTagged": runner.StatusPass}, statuses(results))
}
