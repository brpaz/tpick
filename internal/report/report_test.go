package report_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/brpaz/tpick/internal/report"
	"github.com/brpaz/tpick/internal/runner"
)

func TestWriteHTML(t *testing.T) {
	var b strings.Builder

	err := report.WriteHTML(&b, report.Report{Title: "all tests", Results: []report.Result{
		{Runner: "go", Result: runner.Result{Name: "TestFine", Status: runner.StatusPass, Duration: 2 * time.Second}},
		{Runner: "vitest", Result: runner.Result{Name: "<script>alert(1)</script>", Status: runner.StatusFail, Output: "</pre><img src=x>"}},
	}})

	require.NoError(t, err)
	html := b.String()
	assert.Contains(t, html, "<title>Failed: all tests</title>")
	assert.NotContains(t, html, "<script>alert")
	assert.NotContains(t, html, "<img src=x>")
	assert.Less(t, strings.Index(html, "alert"), strings.Index(html, "TestFine"), "failures come first")
	assert.Contains(t, html, "<option>vitest</option>")
	assert.Contains(t, html, "2s")
}
