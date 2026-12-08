// Package session decides what to run. It is shared by the picker and the
// non-interactive command.
package session

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/brpaz/tpick/internal/history"
	"github.com/brpaz/tpick/internal/runner"
)

// History stores the last run of a project.
type History interface {
	Save(root string, run history.Run) error
	Last(root string) (history.Run, bool, error)
}

// Found is a discovered test and the adapter that runs it.
type Found struct {
	Test    runner.Test
	Adapter runner.Adapter
}

// Target is what one adapter has to run. No tests means all of them.
type Target struct {
	Adapter runner.Adapter
	Tests   []runner.Test
}

// Plan is a selection of tests to run.
type Plan struct {
	Label   string
	Targets []Target
}

// Detect returns the adapters that apply to the project at root.
func Detect(root string, adapters []runner.Adapter) []runner.Adapter {
	var out []runner.Adapter
	for _, a := range adapters {
		if a.Detect(root) {
			out = append(out, a)
		}
	}
	return out
}

// Discover lists the tests of the adapters. It can return tests together with an
// error when only part of the project could be read.
func Discover(ctx context.Context, root string, adapters []runner.Adapter) ([]Found, error) {
	var found []Found
	var errs []error
	for _, a := range adapters {
		tests, err := a.Discover(ctx, root)
		for _, t := range tests {
			found = append(found, Found{t, a})
		}
		errs = append(errs, err)
	}
	return found, errors.Join(errs...)
}

// All selects every test.
func All(adapters []runner.Adapter) Plan {
	targets := make([]Target, len(adapters))
	for i, a := range adapters {
		targets[i] = Target{Adapter: a}
	}
	return Plan{"all tests", targets}
}

// File selects the tests of file. A positive line narrows the selection to the
// innermost test around it, or, when ends are unknown, the one declared above.
func File(root string, found []Found, file string, line int) (Plan, error) {
	want := resolve(file)

	var matches []Found
	for _, f := range found {
		if resolve(filepath.Join(root, f.Test.File)) == want {
			matches = append(matches, f)
		}
	}
	if len(matches) == 0 {
		return Plan{}, fmt.Errorf("no tests in %s", file)
	}

	// Vitest's default patterns also match Playwright specs, whereas Playwright
	// only lists what is in its test directory.
	if slices.ContainsFunc(matches, func(f Found) bool { return f.Adapter.Name() == "playwright" }) {
		matches = slices.DeleteFunc(matches, func(f Found) bool { return f.Adapter.Name() == "vitest" })
	}

	var nearest *Found
	for _, f := range matches {
		inside := f.Test.Line <= line && (f.Test.End == 0 || line <= f.Test.End)
		if inside && (nearest == nil || f.Test.Line > nearest.Test.Line) {
			nearest = &f
		}
	}
	// A line outside every test means the whole file.
	if nearest != nil {
		return Plan{nearest.Test.Name, []Target{{nearest.Adapter, []runner.Test{nearest.Test}}}}, nil
	}

	tests := make([]runner.Test, len(matches))
	for i, f := range matches {
		tests[i] = f.Test
	}
	return Plan{matches[0].Test.File, []Target{{matches[0].Adapter, tests}}}, nil
}

// Last selects what ran previously.
func Last(root string, h History, adapters []runner.Adapter) (Plan, error) {
	none := errors.New("no previous run")
	if h == nil {
		return Plan{}, none
	}
	last, ok, err := h.Last(root)
	if err != nil {
		return Plan{}, err
	}
	plan := Plan{Label: last.Label}
	for _, t := range last.Targets {
		for _, a := range adapters {
			if a.Name() == t.Adapter {
				plan.Targets = append(plan.Targets, Target{a, t.Tests})
			}
		}
	}
	if !ok || len(plan.Targets) == 0 {
		return Plan{}, none
	}
	return plan, nil
}

// Remember records plan as the last run. A nil history is ignored.
func Remember(root string, h History, plan Plan) error {
	if h == nil {
		return nil
	}
	run := history.Run{Label: plan.Label}
	for _, t := range plan.Targets {
		run.Targets = append(run.Targets, history.Target{Adapter: t.Adapter.Name(), Tests: t.Tests})
	}
	return h.Save(root, run)
}

// resolve returns the canonical absolute form of path.
func resolve(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return path
}
