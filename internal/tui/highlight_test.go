package tui

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func TestHighlight(t *testing.T) {
	got := highlight("    x_test.go:9: boom\n\tError: Not equal\n\t\texpected: 1\n\t\tactual  : 2\n")

	plain := ansi.Strip(got)
	assert.Contains(t, plain, "│     x_test.go:9: boom")
	assert.Contains(t, got, locationStyle.Render("x_test.go:9"))
	assert.Contains(t, got, passStyle.Render("        expected: 1"))
	assert.Contains(t, got, failStyle.Render("        actual  : 2"))
}
