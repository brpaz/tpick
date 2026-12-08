// Package playwright is the runner adapter for Playwright Test.
package playwright

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/brpaz/tpick/internal/runner"
	"github.com/brpaz/tpick/internal/runner/node"
	"github.com/brpaz/tpick/internal/runner/proc"
)

// Adapter runs the Playwright Test installed in the project.
type Adapter struct{ args []string }

// New returns a Playwright adapter. The args are added to every test run.
func New(args ...string) *Adapter { return &Adapter{args} }

// Name identifies the runner.
func (a *Adapter) Name() string { return "playwright" }

// Detect reports whether root has a Playwright config.
func (a *Adapter) Detect(root string) bool {
	found, _ := filepath.Glob(filepath.Join(root, "playwright.config.*"))
	return len(found) > 0
}

type location struct {
	File string
	Line int
}

type reportError struct {
	Message  string
	Location location
}

type suite struct {
	Title  string
	Line   int
	Suites []suite
	Specs  []spec
}

type spec struct {
	Title string
	File  string
	Line  int
	Tests []struct {
		ProjectName string
		Status      string
		Results     []struct {
			Duration float64
			Errors   []reportError
			Stdout   []struct{ Text string }
		}
	}
}

type report struct {
	Config struct{ RootDir string }
	Suites []suite
	Errors []reportError
}

// invoke runs "playwright test" with the JSON reporter.
func invoke(ctx context.Context, root string, args ...string) (report, error) {
	var rep report
	bin, err := node.Binary(root, "playwright")
	if err != nil {
		return rep, err
	}
	tmp, err := os.MkdirTemp("", "tpick-playwright-")
	if err != nil {
		return rep, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	file := filepath.Join(tmp, "report.json")

	cmd := proc.Command(ctx, root, bin, append([]string{"test", "--reporter=json"}, args...)...)
	cmd.Env = append(os.Environ(), "PLAYWRIGHT_JSON_OUTPUT_FILE="+file)
	out, runErr := proc.CombinedOutput(cmd)
	if ctx.Err() != nil {
		return rep, ctx.Err()
	}

	data, err := os.ReadFile(file)
	if err != nil {
		return rep, fmt.Errorf("playwright test: %w: %s", errors.Join(runErr, err), strings.TrimSpace(string(out)))
	}
	if err := json.Unmarshal(data, &rep); err != nil {
		return rep, fmt.Errorf("decode playwright report: %w", err)
	}
	return rep, nil
}

// walk calls visit for every spec, with its title prefixed by its describe
// blocks. The outermost suite is the file itself.
func walk(suites []suite, titles []string, file bool, visit func(name string, s spec)) {
	for _, s := range suites {
		path := titles
		if !file {
			path = append(slices.Clone(titles), s.Title)
		}
		for _, sp := range s.Specs {
			visit(strings.Join(append(slices.Clone(path), sp.Title), " > "), sp)
		}
		walk(s.Suites, path, false, visit)
	}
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

// Discover lists the tests without running them.
func (a *Adapter) Discover(ctx context.Context, root string) ([]runner.Test, error) {
	root, err := canonical(root)
	if err != nil {
		return nil, err
	}
	rep, err := invoke(ctx, root, "--list")
	if err != nil {
		return nil, err
	}

	var tests []runner.Test
	walk(rep.Suites, nil, true, func(name string, s spec) {
		file := relative(root, filepath.Join(rep.Config.RootDir, s.File))
		t := runner.Test{Name: name, Package: file, File: file, Line: s.Line}
		// A spec appears once per project.
		if !slices.Contains(tests, t) {
			tests = append(tests, t)
		}
	})

	var errs []error
	for _, e := range rep.Errors {
		errs = append(errs, errors.New(ansi.Strip(e.Message)))
	}
	return tests, errors.Join(errs...)
}

type selection struct {
	file string
	line int
}

// Run executes the tests in every configured project, selected by the line they
// are declared at.
func (a *Adapter) Run(ctx context.Context, root string, tests []runner.Test) ([]runner.Result, error) {
	root, err := canonical(root)
	if err != nil {
		return nil, err
	}

	if len(tests) > 0 {
		current, discoverErr := a.Discover(ctx, root)
		if tests, err = runner.Relocate(tests, current, discoverErr != nil); err != nil {
			return nil, err
		}
	}

	args := slices.Clone(a.args)
	selected := map[selection]bool{}
	for _, t := range tests {
		s := selection{t.File, t.Line}
		if !selected[s] {
			selected[s] = true
			// File filters are regular expressions matched against the full path.
			args = append(args, fmt.Sprintf("^%s:%d", regexp.QuoteMeta(filepath.Join(root, t.File)), t.Line))
		}
	}

	rep, err := invoke(ctx, root, args...)
	if err != nil {
		return nil, err
	}
	return results(root, rep, selected), nil
}

func results(root string, rep report, selected map[selection]bool) []runner.Result {
	var out []runner.Result
	walk(rep.Suites, nil, true, func(name string, s spec) {
		file := relative(root, filepath.Join(rep.Config.RootDir, s.File))
		if len(selected) > 0 && !selected[selection{file, s.Line}] {
			return
		}
		for _, t := range s.Tests {
			r := runner.Result{Name: name, Package: file, File: file, Line: s.Line, Status: runner.StatusPass}
			if t.ProjectName != "" {
				r.Package += " [" + t.ProjectName + "]"
			}
			switch t.Status {
			case "unexpected":
				r.Status = runner.StatusFail
			case "skipped":
				r.Status = runner.StatusSkip
			case "flaky":
				r.Name += " (flaky)"
			}

			// Each retry is a result; the last one is the verdict.
			for i, res := range t.Results {
				r.Duration += time.Duration(res.Duration * float64(time.Millisecond))
				if i < len(t.Results)-1 || r.Status != runner.StatusFail {
					continue
				}
				var b strings.Builder
				for _, e := range res.Errors {
					b.WriteString(ansi.Strip(e.Message) + "\n")
					if e.Location.File == filepath.Join(rep.Config.RootDir, s.File) {
						r.Line = e.Location.Line
					}
				}
				for _, o := range res.Stdout {
					b.WriteString(ansi.Strip(o.Text))
				}
				r.Output = b.String()
			}
			out = append(out, r)
		}
	})

	// Errors outside any test, such as a file that cannot be loaded.
	for _, e := range rep.Errors {
		r := runner.Result{Status: runner.StatusFail, Output: ansi.Strip(e.Message)}
		if e.Location.File != "" {
			r.File, r.Line = relative(root, e.Location.File), e.Location.Line
			r.Package = r.File
		}
		out = append(out, r)
	}
	return out
}
