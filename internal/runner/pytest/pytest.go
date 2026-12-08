// Package pytest is the runner adapter for pytest.
package pytest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	// Embeds the reporting plugin.
	_ "embed"

	"github.com/brpaz/tester/internal/runner"
	"github.com/brpaz/tester/internal/runner/proc"
)

// plugin reports what pytest's own output formats lack, such as line numbers.
//
//go:embed plugin.py
var plugin []byte

const pluginModule = "_tester_report"

// Adapter runs the pytest of the project's environment.
type Adapter struct{ args []string }

// New returns a pytest adapter. The args are added to every test run.
func New(args ...string) *Adapter { return &Adapter{args} }

// Name identifies the runner.
func (a *Adapter) Name() string { return "pytest" }

// Detect reports whether root looks like a project tested with pytest.
func (a *Adapter) Detect(root string) bool {
	for _, pattern := range []string{"pytest.ini", "conftest.py", "test_*.py", "tests/conftest.py", "tests/test_*.py"} {
		if found, _ := filepath.Glob(filepath.Join(root, pattern)); len(found) > 0 {
			return true
		}
	}
	for _, name := range []string{"pyproject.toml", "setup.cfg", "tox.ini"} {
		if data, err := os.ReadFile(filepath.Join(root, name)); err == nil && bytes.Contains(data, []byte("pytest")) {
			return true
		}
	}
	return false
}

// command picks how to invoke pytest: a virtual environment first, then the
// project's package manager, then PATH.
func command(root string) []string {
	exists := func(path string) bool {
		_, err := os.Stat(path)
		return !errors.Is(err, fs.ErrNotExist)
	}
	venvs := []string{filepath.Join(root, ".venv"), filepath.Join(root, "venv"), os.Getenv("VIRTUAL_ENV")}
	for _, venv := range venvs {
		if bin := filepath.Join(venv, "bin", "pytest"); venv != "" && exists(bin) {
			return []string{bin}
		}
	}
	for lock, tool := range map[string]string{"uv.lock": "uv", "poetry.lock": "poetry"} {
		if _, err := exec.LookPath(tool); err == nil && exists(filepath.Join(root, lock)) {
			return []string{tool, "run", "pytest"}
		}
	}
	return []string{"pytest"}
}

type record struct {
	Type     string
	File     string
	Name     string
	Line     int
	Status   string
	Duration float64
	Output   string
}

// invoke runs pytest with the reporting plugin and returns what it recorded,
// along with the command's output and error.
func invoke(ctx context.Context, root string, args ...string) ([]record, []byte, error) {
	tmp, err := os.MkdirTemp("", "tester-pytest-")
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if err := os.WriteFile(filepath.Join(tmp, pluginModule+".py"), plugin, 0o600); err != nil {
		return nil, nil, err
	}
	report := filepath.Join(tmp, "report.jsonl")

	argv := append(command(root), append([]string{"-p", pluginModule}, args...)...)
	cmd := proc.Command(ctx, root, argv[0], argv[1:]...)
	pythonPath := tmp
	if current := os.Getenv("PYTHONPATH"); current != "" {
		pythonPath += string(os.PathListSeparator) + current
	}
	cmd.Env = append(os.Environ(), "PYTHONPATH="+pythonPath, "TESTER_REPORT="+report)
	out, runErr := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}

	data, err := os.ReadFile(report)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}
	var records []record
	dec := json.NewDecoder(bytes.NewReader(data))
	for {
		var r record
		if err := dec.Decode(&r); errors.Is(err, io.EOF) {
			return records, out, runErr
		} else if err != nil {
			return nil, nil, fmt.Errorf("decode pytest report: %w", err)
		}
		records = append(records, r)
	}
}

// failure describes a pytest command that went wrong. Exit code 5 only means
// that no test was collected.
func failure(out []byte, err error) error {
	var exitErr *exec.ExitError
	if err == nil || (errors.As(err, &exitErr) && exitErr.ExitCode() == 5) {
		return nil
	}
	return fmt.Errorf("pytest: %w: %s", err, strings.TrimSpace(string(out)))
}

func canonical(root string) (string, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

func relative(root, path string) string {
	if rel, err := filepath.Rel(root, path); err == nil {
		return rel
	}
	return path
}

// Discover collects the tests. A parametrized test is listed once.
func (a *Adapter) Discover(ctx context.Context, root string) ([]runner.Test, error) {
	root, err := canonical(root)
	if err != nil {
		return nil, err
	}
	records, out, runErr := invoke(ctx, root, "--collect-only", "-q")

	var tests []runner.Test
	for _, r := range records {
		if r.Type != "test" {
			continue
		}
		name, _, _ := strings.Cut(r.Name, "[")
		file := relative(root, r.File)
		t := runner.Test{Name: name, Package: file, File: file, Line: r.Line}
		if !slices.Contains(tests, t) {
			tests = append(tests, t)
		}
	}
	return tests, failure(out, runErr)
}

// Run executes the tests, selected by node id.
func (a *Adapter) Run(ctx context.Context, root string, tests []runner.Test) ([]runner.Result, error) {
	root, err := canonical(root)
	if err != nil {
		return nil, err
	}
	args := slices.Clone(a.args)
	for _, t := range tests {
		args = append(args, t.File+"::"+t.Name)
	}
	records, out, runErr := invoke(ctx, root, args...)

	results := toResults(root, records)
	failed := slices.ContainsFunc(results, func(r runner.Result) bool { return r.Status == runner.StatusFail })
	if failed {
		return results, nil
	}
	return results, failure(out, runErr)
}

// toResults merges the phases of each test into one result.
func toResults(root string, records []record) []runner.Result {
	var results []runner.Result
	index := map[[2]string]int{}
	for _, r := range records {
		if r.Type != "result" {
			continue
		}
		status := runner.StatusPass
		switch r.Status {
		case "failed":
			status = runner.StatusFail
		case "skipped":
			status = runner.StatusSkip
		}
		file := relative(root, r.File)
		key := [2]string{file, r.Name}
		i, seen := index[key]
		if !seen {
			i = len(results)
			index[key] = i
			results = append(results, runner.Result{
				Name: r.Name, Package: file, Status: status, File: file, Line: max(r.Line, 1),
			})
		}
		res := &results[i]
		res.Duration += time.Duration(r.Duration * float64(time.Second))
		res.Output += r.Output
		if status == runner.StatusFail {
			res.Status = status
		}
		if r.Line > 0 {
			res.Line = r.Line
		}
	}
	return results
}
