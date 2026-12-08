// Package vitest is the runner adapter for Vitest. It needs Vitest 3 or later,
// for the "file:line" filter.
package vitest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/brpaz/tpick/internal/runner"
	"github.com/brpaz/tpick/internal/runner/node"
	"github.com/brpaz/tpick/internal/runner/proc"
)

// Adapter runs the Vitest installed in the project.
type Adapter struct{ args []string }

// New returns a Vitest adapter. The args are added to every test run.
func New(args ...string) *Adapter { return &Adapter{args} }

// Name identifies the runner.
func (a *Adapter) Name() string { return "vitest" }

// Detect reports whether root has a Vitest config or depends on Vitest.
func (a *Adapter) Detect(root string) bool {
	if found, _ := filepath.Glob(filepath.Join(root, "vitest.config.*")); len(found) > 0 {
		return true
	}
	data, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		return false
	}
	var pkg struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if json.Unmarshal(data, &pkg) != nil {
		return false
	}
	return pkg.Dependencies["vitest"] != "" || pkg.DevDependencies["vitest"] != ""
}

// canonical returns root in the form Vitest reports paths in.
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

type location struct{ Line int }

// Discover lists the tests with "vitest list".
func (a *Adapter) Discover(ctx context.Context, root string) ([]runner.Test, error) {
	root, err := canonical(root)
	if err != nil {
		return nil, err
	}
	bin, err := node.Binary(root, "vitest")
	if err != nil {
		return nil, err
	}

	out, err := proc.Output(proc.Command(ctx, root, bin, "list", "--json", "--includeTaskLocation"))
	if err != nil {
		return nil, proc.Error("vitest list", err)
	}
	// Config files and plugins may log before the JSON array.
	if i := bytes.Index(out, []byte("[\n")); i > 0 {
		out = out[i:]
	}

	var listed []struct {
		Name     string
		File     string
		Location location
	}
	if err := json.Unmarshal(out, &listed); err != nil {
		return nil, fmt.Errorf("decode vitest list output: %w", err)
	}

	tests := make([]runner.Test, len(listed))
	for i, l := range listed {
		file := relative(root, l.File)
		tests[i] = runner.Test{Name: l.Name, Package: file, File: file, Line: l.Location.Line}
	}
	return tests, nil
}

type report struct {
	TestResults []struct {
		Name             string
		Status           string
		Message          string
		AssertionResults []struct {
			AncestorTitles  []string
			Title           string
			Status          string
			Duration        float64
			FailureMessages []string
			Location        location
		}
	}
}

type selection struct {
	file string
	line int
}

// Run executes the tests, selected by the line they are declared at.
func (a *Adapter) Run(ctx context.Context, root string, tests []runner.Test) ([]runner.Result, error) {
	root, err := canonical(root)
	if err != nil {
		return nil, err
	}
	bin, err := node.Binary(root, "vitest")
	if err != nil {
		return nil, err
	}

	if len(tests) > 0 {
		current, discoverErr := a.Discover(ctx, root)
		if tests, err = runner.Relocate(tests, current, discoverErr != nil); err != nil {
			return nil, err
		}
	}

	tmp, err := os.MkdirTemp("", "tpick-vitest-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	reportFile := filepath.Join(tmp, "report.json")

	args := []string{"run", "--reporter=json", "--outputFile=" + reportFile, "--includeTaskLocation"}
	args = append(args, a.args...)
	selected := map[selection]bool{}
	for _, t := range tests {
		s := selection{t.File, t.Line}
		if !selected[s] {
			selected[s] = true
			// Filters match any part of a path, so only the full one names one file.
			args = append(args, fmt.Sprintf("%s:%d", filepath.Join(root, t.File), t.Line))
		}
	}

	out, runErr := proc.CombinedOutput(proc.Command(ctx, root, bin, args...))
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	data, err := os.ReadFile(reportFile)
	if err != nil {
		return nil, fmt.Errorf("vitest run: %w: %s", errors.Join(runErr, err), strings.TrimSpace(string(out)))
	}
	var rep report
	if err := json.Unmarshal(data, &rep); err != nil {
		return nil, fmt.Errorf("decode vitest report: %w", err)
	}
	found := results(root, rep, selected)
	// Coverage thresholds and unhandled errors fail a run without failing a test.
	failed := slices.ContainsFunc(found, func(r runner.Result) bool { return r.Status == runner.StatusFail })
	if runErr != nil && !failed {
		return found, fmt.Errorf("vitest run: %w: %s", runErr, strings.TrimSpace(string(out)))
	}
	return found, nil
}

// results converts the report, keeping only the selected tests: Vitest also
// lists the other tests of a filtered file, as skipped.
func results(root string, rep report, selected map[selection]bool) []runner.Result {
	var out []runner.Result
	for _, f := range rep.TestResults {
		file := relative(root, f.Name)

		failed := false
		for _, r := range f.AssertionResults {
			if len(selected) > 0 && !selected[selection{file, r.Location.Line}] {
				continue
			}
			status := runner.StatusSkip
			switch r.Status {
			case "passed":
				status = runner.StatusPass
			case "failed":
				status, failed = runner.StatusFail, true
			}
			message := clean(strings.Join(r.FailureMessages, "\n"))
			out = append(out, runner.Result{
				Name:     strings.Join(append(slices.Clone(r.AncestorTitles), r.Title), " > "),
				Package:  file,
				Status:   status,
				Duration: time.Duration(r.Duration * float64(time.Millisecond)),
				Output:   message,
				File:     file,
				Line:     failureLine(message, f.Name, r.Location.Line),
			})
		}

		// Import and setup errors belong to the file, not to a test.
		if f.Status == "failed" && !failed && f.Message != "" {
			out = append(out, runner.Result{
				Package: file,
				Status:  runner.StatusFail,
				Output:  clean(f.Message),
				File:    file,
				Line:    failureLine(f.Message, f.Name, 1),
			})
		}
	}
	return out
}

// clean removes the stack frames inside dependencies and Node itself.
func clean(message string) string {
	var b strings.Builder
	for line := range strings.Lines(message) {
		frame := strings.HasPrefix(strings.TrimSpace(line), "at ")
		if frame && (strings.Contains(line, "node_modules") || strings.Contains(line, "node:") || strings.Contains(line, "<anonymous>")) {
			continue
		}
		b.WriteString(line)
	}
	return b.String()
}

// failureLine returns the first line of path named in message, or fallback.
func failureLine(message, path string, fallback int) int {
	m := regexp.MustCompile(regexp.QuoteMeta(path) + `:(\d+)`).FindStringSubmatch(message)
	if m == nil {
		return fallback
	}
	line, err := strconv.Atoi(m[1])
	if err != nil {
		return fallback
	}
	return line
}
