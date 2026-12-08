package cargo

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/brpaz/tpick/internal/runner"
	"github.com/brpaz/tpick/internal/runner/proc"
)

// Run invokes cargo once per target, so that every result can be attributed to
// its target.
func (a *Adapter) Run(ctx context.Context, root string, tests []runner.Test) ([]runner.Result, error) {
	ws, err := metadata(ctx, root)
	if err != nil {
		return nil, err
	}

	names := map[string][]string{}
	for _, t := range tests {
		names[t.Package] = append(names[t.Package], t.Name)
	}

	var results []runner.Result
	for _, t := range ws.targets {
		var invocations [][]string
		switch selected, ok := names[t.id()]; {
		case ok:
			invocations = [][]string{slices.Concat(t.flags(), a.args, []string{"--", "--exact"}, selected)}
		case len(tests) > 0:
			continue
		// A workspace can be larger than the directory tpick runs in.
		case !filepath.IsLocal(relative(root, t.manifest)):
			continue
		default:
			if t.tested {
				invocations = [][]string{slices.Concat(t.flags(), a.args)}
			}
			if t.doctest {
				invocations = append(invocations, slices.Concat([]string{"test", "--package", t.pkg, "--doc"}, a.args))
			}
		}

		for _, args := range invocations {
			out, runErr := proc.CombinedOutput(proc.Command(ctx, root, "cargo", args...))
			if ctx.Err() != nil {
				return results, ctx.Err()
			}
			// Like "cargo test", running all leaves out targets whose features are off.
			if len(tests) == 0 && runErr != nil && strings.Contains(string(out), "requires the features") {
				continue
			}
			found := parse(string(out), t.id())
			failed := slices.ContainsFunc(found, func(r runner.Result) bool { return r.Status == runner.StatusFail })

			// Without a failing test, a non-zero exit is a build or harness error.
			var exitErr *exec.ExitError
			if runErr != nil && !failed {
				if !errors.As(runErr, &exitErr) {
					return results, proc.Error("cargo test", runErr)
				}
				found = append(found, runner.Result{Package: t.id(), Status: runner.StatusFail, Output: string(out)})
			}
			for i := range found {
				locate(&found[i], root, ws.root)
			}
			results = append(results, found...)
		}
	}
	return results, nil
}

var (
	resultLine   = regexp.MustCompile(`^test (.+?)(?: - should panic)? \.\.\. (ok|FAILED|ignored)\b`)
	outputHeader = regexp.MustCompile(`^---- (.+) stdout ----$`)
	// sourceLine matches panic messages and compiler diagnostics.
	sourceLine = regexp.MustCompile(`(?:panicked at |--> )([^\s:]+\.rs):(\d+)`)
)

// parse reads the human readable output of the test harness, its JSON format
// being unstable.
func parse(out, pkg string) []runner.Result {
	statuses := map[string]runner.Status{"ok": runner.StatusPass, "FAILED": runner.StatusFail, "ignored": runner.StatusSkip}
	var results []runner.Result
	outputs := map[string]*strings.Builder{}
	var current *strings.Builder

	for line := range strings.Lines(out) {
		trimmed := strings.TrimRight(line, "\r\n")
		if m := outputHeader.FindStringSubmatch(trimmed); m != nil {
			current = &strings.Builder{}
			outputs[m[1]] = current
			continue
		}
		if trimmed == "failures:" || strings.HasPrefix(trimmed, "test result:") {
			current = nil
			continue
		}
		if current != nil {
			current.WriteString(line)
			continue
		}
		if m := resultLine.FindStringSubmatch(trimmed); m != nil {
			results = append(results, runner.Result{Name: m[1], Package: pkg, Status: statuses[m[2]]})
		}
	}

	for i := range results {
		if b := outputs[results[i].Name]; b != nil {
			results[i].Output = b.String()
		}
	}
	return results
}

// locate points a failure at the line named in its output.
func locate(r *runner.Result, root, workspaceRoot string) {
	if r.Status != runner.StatusFail {
		return
	}
	m := sourceLine.FindStringSubmatch(r.Output)
	if m == nil {
		return
	}
	path := m[1]
	if !filepath.IsAbs(path) {
		path = filepath.Join(workspaceRoot, path)
	}
	r.File = relative(root, path)
	r.Line, _ = strconv.Atoi(m[2])
}
