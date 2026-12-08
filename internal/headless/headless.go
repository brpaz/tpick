// Package headless runs tests without the picker, for scripts and CI.
package headless

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/brpaz/tpick/internal/report"
	"github.com/brpaz/tpick/internal/runner"
	"github.com/brpaz/tpick/internal/session"
)

// ErrFailed is returned when tests fail, cannot run, or none run.
var ErrFailed = errors.New("tests failed")

// Options configures a run. Without File or Last, every test runs.
type Options struct {
	Root     string
	Adapters []runner.Adapter
	// History is optional.
	History session.History
	File    string
	Line    int
	Last    bool
	Out     io.Writer
}

func plan(ctx context.Context, opts Options) (session.Plan, error) {
	adapters := session.Detect(opts.Root, opts.Adapters)
	if len(adapters) == 0 {
		return session.Plan{}, errors.New("no supported test runner found here")
	}
	switch {
	case opts.Last:
		return session.Last(opts.Root, opts.History, adapters)
	case opts.File != "":
		found, discoverErr := session.Discover(ctx, opts.Root, adapters)
		p, err := session.File(opts.Root, found, opts.File, opts.Line)
		if err != nil {
			return p, errors.Join(err, discoverErr)
		}
		return p, nil
	}
	return session.All(adapters), nil
}

// Run executes the selection, printing results as each runner finishes. The
// report is complete even when the error is ErrFailed.
func Run(ctx context.Context, opts Options) (report.Report, error) {
	p, err := plan(ctx, opts)
	if err != nil {
		return report.Report{}, err
	}
	if err := session.Remember(opts.Root, opts.History, p); err != nil {
		fmt.Fprintf(opts.Out, "warning: could not save run: %v\n", err)
	}

	rep := report.Report{Title: p.Label, Started: time.Now()}
	for _, t := range p.Targets {
		results, err := t.Adapter.Run(ctx, opts.Root, t.Tests)
		if ctx.Err() != nil {
			return rep, ctx.Err()
		}
		for _, r := range results {
			rep.Results = append(rep.Results, report.Result{Result: r, Runner: t.Adapter.Name()})
			printResult(opts.Out, r)
		}
		if err != nil {
			rep.Errors = append(rep.Errors, err.Error())
			fmt.Fprintf(opts.Out, "error: %v\n", err)
		}
	}
	rep.Duration = time.Since(rep.Started)

	fmt.Fprintf(opts.Out, "\n%d passed, %d failed, %d skipped in %s\n",
		rep.Count(runner.StatusPass), rep.Count(runner.StatusFail), rep.Count(runner.StatusSkip),
		rep.Duration.Round(time.Millisecond))

	if rep.Failed() || len(rep.Results) == 0 {
		return rep, ErrFailed
	}
	return rep, nil
}

func printResult(w io.Writer, r runner.Result) {
	name := r.Name
	if name == "" {
		name = "package failed"
	}
	fmt.Fprintf(w, "%-4s %s (%s)\n", strings.ToUpper(string(r.Status)), name, r.Package)
	if r.Status == runner.StatusFail {
		for line := range strings.Lines(strings.TrimSpace(r.Output)) {
			fmt.Fprintf(w, "     %s", line)
		}
		fmt.Fprintln(w)
	}
}
