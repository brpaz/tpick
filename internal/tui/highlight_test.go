package tui

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func TestHighlight(t *testing.T) {
	got := highlight("=== RUN   TestX\n    x_test.go:9: boom\n\tError: Not equal\n\t\texpected: 1\n\t\tactual  : 2\n--- FAIL: TestX (0.00s)\n")

	plain := ansi.Strip(got)
	assert.NotContains(t, plain, "=== RUN")
	assert.NotContains(t, plain, "--- FAIL")
	assert.Contains(t, plain, "│     x_test.go:9: boom")
	assert.Contains(t, got, locationStyle.Render("x_test.go:9"))
	assert.Contains(t, got, passStyle.Render("        expected: 1"))
	assert.Contains(t, got, failStyle.Render("        actual  : 2"))
}
