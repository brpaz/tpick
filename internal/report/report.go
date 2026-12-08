// Package report renders test results as a self-contained HTML page.
package report

import (
	"html/template"
	"io"
	"slices"
	"strings"
	"time"

	_ "embed"

	"github.com/brpaz/tpick/internal/runner"
)

//go:embed report.html.tmpl
var page string

var tmpl = template.Must(template.New("report").Funcs(template.FuncMap{
	"duration": func(d time.Duration) string {
		if d == 0 {
			return ""
		}
		return d.Round(time.Millisecond).String()
	},
}).Parse(page))

// Result is a test result and the runner that produced it.
type Result struct {
	runner.Result
	Runner string
}

// Report is one run.
type Report struct {
	Title    string
	Started  time.Time
	Duration time.Duration
	Results  []Result
	// Errors are failures of the runners themselves.
	Errors []string
}

// Count returns how many results have the status.
func (r Report) Count(status runner.Status) int {
	n := 0
	for _, res := range r.Results {
		if res.Status == status {
			n++
		}
	}
	return n
}

// Failed reports whether the run as a whole did not succeed.
func (r Report) Failed() bool {
	return len(r.Errors) > 0 || r.Count(runner.StatusFail) > 0
}

type view struct {
	Report
	Sorted  []Result
	Runners []string
	Slowest []Result
	Passed  int
	Fails   int
	Skipped int
}

// WriteHTML renders r. Test names and output are escaped.
func WriteHTML(w io.Writer, r Report) error {
	v := view{
		Report:  r,
		Sorted:  slices.Clone(r.Results),
		Passed:  r.Count(runner.StatusPass),
		Fails:   r.Count(runner.StatusFail),
		Skipped: r.Count(runner.StatusSkip),
	}

	order := []runner.Status{runner.StatusFail, runner.StatusSkip, runner.StatusPass}
	slices.SortStableFunc(v.Sorted, func(a, b Result) int {
		return slices.Index(order, a.Status) - slices.Index(order, b.Status)
	})

	for _, res := range r.Results {
		if !slices.Contains(v.Runners, res.Runner) {
			v.Runners = append(v.Runners, res.Runner)
		}
		// Subtests would repeat the time of their parent.
		if res.Duration >= time.Millisecond && !res.Subtest {
			v.Slowest = append(v.Slowest, res)
		}
	}
	slices.SortStableFunc(v.Slowest, func(a, b Result) int { return int(b.Duration - a.Duration) })
	v.Slowest = v.Slowest[:min(len(v.Slowest), 10)]

	for i := range v.Sorted {
		v.Sorted[i].Output = strings.TrimSpace(v.Sorted[i].Output)
	}
	return tmpl.Execute(w, v)
}
