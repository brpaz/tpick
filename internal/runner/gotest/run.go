package gotest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/brpaz/tpick/internal/runner"
	"github.com/brpaz/tpick/internal/runner/proc"
)

// Run invokes "go test" once per package, so that a test name selected in one
// package does not also match a namesake in another. Each subtest takes its own
// invocation, because -run filters every nesting level independently.
func (a *Adapter) Run(ctx context.Context, root string, tests []runner.Test) ([]runner.Result, error) {
	if len(tests) == 0 {
		return a.goTest(ctx, root, "./...")
	}

	var results []runner.Result
	for _, inv := range invocations(tests) {
		found, err := a.goTest(ctx, root, "-run", inv.pattern, inv.pkg)
		if err != nil {
			return results, err
		}
		results = append(results, found...)
	}
	return results, nil
}

type invocation struct{ pkg, pattern string }

func invocations(tests []runner.Test) []invocation {
	selected := map[[2]string]bool{}
	for _, t := range tests {
		selected[[2]string{t.Package, t.Name}] = true
	}
	// A subtest is already covered when one of its parents is selected.
	covered := func(pkg, name string) bool {
		for i := strings.LastIndex(name, "/"); i >= 0; i = strings.LastIndex(name, "/") {
			name = name[:i]
			if selected[[2]string{pkg, name}] {
				return true
			}
		}
		return false
	}

	var packages []string
	top := map[string][]string{}
	var subs []invocation
	for _, t := range tests {
		if !slices.Contains(packages, t.Package) {
			packages = append(packages, t.Package)
		}
		switch {
		case !strings.Contains(t.Name, "/"):
			top[t.Package] = append(top[t.Package], regexp.QuoteMeta(t.Name))
		case !covered(t.Package, t.Name):
			parts := strings.Split(t.Name, "/")
			for i, p := range parts {
				parts[i] = "^" + regexp.QuoteMeta(p) + "$"
			}
			subs = append(subs, invocation{t.Package, strings.Join(parts, "/")})
		}
	}

	var out []invocation
	for _, pkg := range packages {
		if names := top[pkg]; len(names) > 0 {
			slices.Sort(names)
			out = append(out, invocation{pkg, "^(" + strings.Join(slices.Compact(names), "|") + ")$"})
		}
		for _, sub := range subs {
			if sub.pkg == pkg && !slices.Contains(out, sub) {
				out = append(out, sub)
			}
		}
	}
	return out
}

func (a *Adapter) goTest(ctx context.Context, root string, args ...string) ([]runner.Result, error) {
	args = slices.Concat([]string{"test", "-json", "-count=1"}, a.args, args)
	// -count=1 bypasses the test cache: an explicit run must execute.
	out, runErr := proc.Output(goCommand(ctx, root, args...))
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	results, err := parseEvents(bytes.NewReader(out))
	if err != nil {
		return nil, err
	}

	// A non-zero exit is expected for failing tests. Without any failure in the
	// results, the command itself went wrong.
	failed := slices.ContainsFunc(results, func(r runner.Result) bool { return r.Status == runner.StatusFail })
	var exitErr *exec.ExitError
	// A directory of a module can hold no Go package at all.
	if errors.As(runErr, &exitErr) && len(results) == 0 && bytes.Contains(exitErr.Stderr, []byte("matched no packages")) {
		return nil, nil
	}
	if runErr != nil && (!errors.As(runErr, &exitErr) || !failed) {
		return results, proc.Error("go test", runErr)
	}
	return results, nil
}

// event is a line of "go test -json" output.
type event struct {
	Action      string
	Package     string
	Test        string
	Output      string
	Elapsed     float64
	ImportPath  string
	FailedBuild string
}

func parseEvents(r io.Reader) ([]runner.Result, error) {
	type key struct{ pkg, test string }
	outputs := map[key]*strings.Builder{}
	builds := map[string]*strings.Builder{}
	failedTests := map[string]bool{}
	var results []runner.Result

	appendTo := func(b *strings.Builder, s string) *strings.Builder {
		if b == nil {
			b = &strings.Builder{}
		}
		b.WriteString(s)
		return b
	}
	text := func(b *strings.Builder) string {
		if b == nil {
			return ""
		}
		return b.String()
	}

	dec := json.NewDecoder(r)
	for {
		var e event
		if err := dec.Decode(&e); errors.Is(err, io.EOF) {
			return results, nil
		} else if err != nil {
			return nil, fmt.Errorf("decode go test output: %w", err)
		}

		k := key{e.Package, e.Test}
		switch e.Action {
		case "output":
			if isProgress(e.Output) {
				continue
			}
			outputs[k] = appendTo(outputs[k], e.Output)
		case "build-output":
			builds[e.ImportPath] = appendTo(builds[e.ImportPath], e.Output)
		case "pass", "fail", "skip":
			status := runner.Status(e.Action)
			// A package result only matters when no test explains the failure.
			if e.Test == "" && (status != runner.StatusFail || failedTests[e.Package]) {
				continue
			}
			if e.Test != "" && status == runner.StatusFail {
				failedTests[e.Package] = true
			}
			results = append(results, runner.Result{
				Name:     e.Test,
				Subtest:  strings.Contains(e.Test, "/"),
				Package:  e.Package,
				Status:   status,
				Duration: time.Duration(e.Elapsed * float64(time.Second)),
				Output:   text(builds[e.FailedBuild]) + text(outputs[k]),
			})
		}
	}
}

// isProgress matches the lines of "go test" that only repeat a result's name and
// status.
func isProgress(line string) bool {
	line = strings.TrimSpace(line)
	return line == "FAIL" || strings.HasPrefix(line, "=== ") ||
		strings.HasPrefix(line, "--- FAIL:") || strings.HasPrefix(line, "--- PASS:")
}
