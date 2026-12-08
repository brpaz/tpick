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

	"github.com/brpaz/tester/internal/runner"
	"github.com/brpaz/tester/internal/runner/proc"
)

// Run invokes "go test" once per package, so that a test name selected in one
// package does not also match a namesake in another.
func (a *Adapter) Run(ctx context.Context, root string, tests []runner.Test) ([]runner.Result, error) {
	if len(tests) == 0 {
		return a.goTest(ctx, root, "./...")
	}

	var packages []string
	names := map[string][]string{}
	for _, t := range tests {
		if _, ok := names[t.Package]; !ok {
			packages = append(packages, t.Package)
		}
		// Subtests run through their top level test.
		top, _, _ := strings.Cut(t.Name, "/")
		names[t.Package] = append(names[t.Package], regexp.QuoteMeta(top))
	}

	var results []runner.Result
	for _, pkg := range packages {
		slices.Sort(names[pkg])
		pattern := "^(" + strings.Join(slices.Compact(names[pkg]), "|") + ")$"

		found, err := a.goTest(ctx, root, "-run", pattern, pkg)
		if err != nil {
			return results, err
		}
		results = append(results, found...)
	}
	return results, nil
}

func (a *Adapter) goTest(ctx context.Context, root string, args ...string) ([]runner.Result, error) {
	args = slices.Concat([]string{"test", "-json", "-count=1"}, a.args, args)
	// -count=1 bypasses the test cache: an explicit run must execute.
	out, runErr := goCommand(ctx, root, args...).Output()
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
