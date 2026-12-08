package cargo_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/brpaz/tpick/internal/runner"
	"github.com/brpaz/tpick/internal/runner/cargo"
)

const lib = `//! mod ignored_in_comment {
mod math;

/// ` + "```" + `
/// assert!(true);
/// ` + "```" + `
pub fn two() -> i32 { 2 }

pub fn noise<'a>(s: &'a str) -> (&'a str, char, &'static str) { (s, '{', r#"mod fake { #[test] fn no() {}"#) }

/* #[test] fn commented() {} */

#[cfg(test)]
mod tests {
    #[test]
    fn ok() { let _ = "}"; }

    #[test]
    fn bad() {
        println!("printed");
        assert_eq!(super::two(), 3);
    }

    #[test]
    #[ignore]
    fn later() {}
}
`

func project(t *testing.T, files map[string]string) string {
	t.Helper()
	if err := exec.Command("cargo", "--version").Run(); err != nil {
		t.Skip("no working cargo in PATH")
	}
	root := t.TempDir()
	files["Cargo.toml"] = "[package]\nname = \"demo\"\nversion = \"0.1.0\"\nedition = \"2021\"\n"
	for name, content := range files {
		path := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}
	return root
}

func sample(t *testing.T) string {
	return project(t, map[string]string{
		"src/lib.rs":  lib,
		"src/math.rs": "#[cfg(test)]\nmod t {\n    #[test]\n    fn adds() {}\n}\n",
		"tests/it.rs": "#[test]\nfn ok() {}\n",
	})
}

func byKey(results []runner.Result) map[string]runner.Result {
	out := map[string]runner.Result{}
	for _, r := range results {
		out[r.Package+"/"+r.Name] = r
	}
	return out
}

func TestDiscover(t *testing.T) {
	tests, err := cargo.New().Discover(context.Background(), sample(t))

	require.NoError(t, err)
	var names []string
	for _, test := range tests {
		names = append(names, test.Name)
	}
	assert.ElementsMatch(t, []string{"math::t::adds", "tests::ok", "tests::bad", "tests::later", "ok"}, names)
	assert.Contains(t, tests, runner.Test{Name: "tests::bad", Package: "demo lib demo", File: filepath.Join("src", "lib.rs"), Line: 18})
}

func TestRunSelection(t *testing.T) {
	results, err := cargo.New().Run(context.Background(), sample(t), []runner.Test{
		{Name: "tests::bad", Package: "demo lib demo"},
		{Name: "math::t::adds", Package: "demo lib demo"},
	})

	require.NoError(t, err)
	require.Len(t, results, 2)
	bad := byKey(results)["demo lib demo/tests::bad"]
	assert.Equal(t, runner.StatusFail, bad.Status)
	assert.Contains(t, bad.Output, "printed")
	assert.Equal(t, filepath.Join("src", "lib.rs"), bad.File)
	assert.Equal(t, 21, bad.Line)
}

func TestRunAll(t *testing.T) {
	results, err := cargo.New().Run(context.Background(), sample(t), nil)

	require.NoError(t, err)
	got := byKey(results)
	assert.Equal(t, runner.StatusPass, got["demo test it/ok"].Status)
	assert.Equal(t, runner.StatusSkip, got["demo lib demo/tests::later"].Status)
	// Five tests and one doctest.
	assert.Len(t, results, 6)
}

func TestBuildError(t *testing.T) {
	root := project(t, map[string]string{"src/lib.rs": "#[test]\nfn broken() { nope(); }\n"})

	results, err := cargo.New().Run(context.Background(), root, []runner.Test{{Name: "broken", Package: "demo lib demo"}})

	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Empty(t, results[0].Name)
	assert.Contains(t, results[0].Output, "nope")
	assert.Equal(t, 2, results[0].Line)
}

func TestRunAllSkipsWhatCargoTestSkips(t *testing.T) {
	root := project(t, map[string]string{
		"src/lib.rs":       "#[test]\nfn ok() {}\n",
		"src/bin/gated.rs": "fn main() {}\n",
		"src/bin/off.rs":   "fn main() {}\n#[test]\nfn bad() { panic!() }\n",
	})
	manifest := filepath.Join(root, "Cargo.toml")
	data, err := os.ReadFile(manifest)
	require.NoError(t, err)
	data = append(data, "[features]\ncli = []\n[[bin]]\nname = \"gated\"\nrequired-features = [\"cli\"]\n[[bin]]\nname = \"off\"\ntest = false\n"...)
	require.NoError(t, os.WriteFile(manifest, data, 0o600))

	results, err := cargo.New().Run(context.Background(), root, nil)

	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Equal(t, runner.StatusPass, results[0].Status)
}

func TestRunAllStaysInTheWorkspaceMember(t *testing.T) {
	root := project(t, map[string]string{})
	for name, content := range map[string]string{
		"Cargo.toml":   "[workspace]\nmembers = [\"a\", \"b\"]\nresolver = \"2\"\n",
		"a/Cargo.toml": "[package]\nname = \"a\"\nversion = \"0.1.0\"\nedition = \"2021\"\n",
		"a/src/lib.rs": "#[test]\nfn ok() {}\n",
		"b/Cargo.toml": "[package]\nname = \"b\"\nversion = \"0.1.0\"\nedition = \"2021\"\n",
		"b/src/lib.rs": "#[test]\nfn bad() { panic!() }\n",
	} {
		path := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}

	results, err := cargo.New().Run(context.Background(), filepath.Join(root, "a"), nil)

	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Equal(t, "a lib a", results[0].Package)
}
