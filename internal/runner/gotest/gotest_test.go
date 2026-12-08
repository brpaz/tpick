package gotest_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/brpaz/tpick/internal/runner"
	"github.com/brpaz/tpick/internal/runner/gotest"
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
	assert.ElementsMatch(t, []string{"TestOK", "TestOK/sub_case", "TestOKToo", "TestBad", "TestSkipped", "FuzzThing", "Example_run", "TestExternal"}, names(tests))
	assert.Equal(t, runner.Test{Name: "TestOK", Package: "example.com/sample/a", File: filepath.Join("a", "a_test.go"), Line: 9, End: 9}, tests[0])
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
			assert.NotContains(t, r.Output, "=== RUN")
			assert.NotContains(t, r.Output, "--- FAIL")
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

const subtestSource = `package a

import "testing"

var shared = []string{"from package var"}

func TestTable(t *testing.T) {
	cases := []struct {
		name string
		n    int
	}{
		{name: "keyed case", n: 1},
		{"positional (case)", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Run("nested", func(t *testing.T) {})
		})
	}
}

func TestMap(t *testing.T) {
	for name := range map[string]int{
		"first": 1,
		"second": 2,
	} {
		t.Run(name, func(t *testing.T) {})
	}
	for _, v := range shared {
		t.Run(v, func(t *testing.T) {})
	}
	t.Run("comp" + "uted", func(t *testing.T) {})
}
`

func TestDiscoverSubtests(t *testing.T) {
	root := writeModule(t, map[string]string{"a/a_test.go": subtestSource})

	tests, err := gotest.New().Discover(context.Background(), root)

	require.NoError(t, err)
	assert.Equal(t, []string{
		"TestTable",
		"TestTable/keyed_case", "TestTable/keyed_case/nested",
		"TestTable/positional_(case)", "TestTable/positional_(case)/nested",
		"TestMap", "TestMap/first", "TestMap/second", "TestMap/from_package_var",
	}, names(tests))
	assert.Equal(t, 13, tests[3].Line)
	assert.Equal(t, 13, tests[3].End)
}

func TestRunSelectedSubtests(t *testing.T) {
	root := writeModule(t, map[string]string{"a/a_test.go": subtestSource})
	pkg := "example.com/sample/a"
	run := func(selected ...string) map[string]runner.Status {
		var tests []runner.Test
		for _, name := range selected {
			tests = append(tests, runner.Test{Name: name, Package: pkg})
		}
		results, err := gotest.New().Run(context.Background(), root, tests)
		require.NoError(t, err)
		return statuses(results)
	}

	assert.Equal(t, map[string]runner.Status{
		pkg + " TestTable":                          runner.StatusPass,
		pkg + " TestTable/positional_(case)":        runner.StatusPass,
		pkg + " TestTable/positional_(case)/nested": runner.StatusPass,
		pkg + " TestMap":                            runner.StatusPass,
		pkg + " TestMap/second":                     runner.StatusPass,
	}, run("TestTable/positional_(case)", "TestMap/second"))

	// A selected parent covers its subtests, computed names included.
	assert.Len(t, run("TestMap", "TestMap/first"), 5)
}

func TestRunAllInADirectoryWithoutPackages(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module demo\n\ngo 1.26\n"), 0o600))
	web := filepath.Join(root, "web")
	require.NoError(t, os.Mkdir(web, 0o750))

	results, err := gotest.New().Run(context.Background(), web, nil)

	require.NoError(t, err)
	assert.Empty(t, results)
}
