package tui

import (
	"regexp"
	"strings"

	"charm.land/lipgloss/v2"
)

var (
	badgeStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.BrightWhite).Background(lipgloss.Red).Padding(0, 1)
	barStyle      = lipgloss.NewStyle().Foreground(lipgloss.Red)
	locationStyle = lipgloss.NewStyle().Foreground(lipgloss.Cyan).Underline(true)
	errorStyle    = lipgloss.NewStyle().Foreground(lipgloss.Red).Bold(true)
)

var errorLine = regexp.MustCompile(`^\w*Error:`)

// highlight formats the output of a failed test: it drops the progress lines of
// "go test", which repeat the header, and colours what explains the failure.
func highlight(output string) string {
	var b strings.Builder
	inDiff := false
	for line := range strings.Lines(strings.ReplaceAll(output, "\t", "    ")) {
		line = strings.TrimRight(line, "\r\n")
		trimmed := strings.TrimSpace(line)

		if strings.HasPrefix(trimmed, "=== ") || strings.HasPrefix(trimmed, "--- FAIL:") ||
			strings.HasPrefix(trimmed, "--- PASS:") || trimmed == "FAIL" {
			continue
		}

		switch {
		case strings.HasPrefix(trimmed, "panic:"), errorLine.MatchString(trimmed),
			// pytest marks the lines that explain an assertion with "E".
			strings.HasPrefix(line, "E "):
			line = errorStyle.Render(line)
		// In an assertion diff "-" is the expected value and "+" the actual one.
		case strings.HasPrefix(trimmed, "expected"), strings.HasPrefix(trimmed, "Expected"), inDiff && strings.HasPrefix(trimmed, "-"):
			line = passStyle.Render(line)
		case strings.HasPrefix(trimmed, "actual"), strings.HasPrefix(trimmed, "Received"), inDiff && strings.HasPrefix(trimmed, "+"):
			line = failStyle.Render(line)
		default:
			line = fileLine.ReplaceAllStringFunc(line, func(s string) string { return locationStyle.Render(s) })
		}
		inDiff = (inDiff && trimmed != "") || trimmed == "Diff:"

		b.WriteString(barStyle.Render("  │ ") + line + "\n")
	}
	return b.String()
}
