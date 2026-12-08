package runner

import (
	"fmt"
	"strings"
)

// Relocate moves a selection to where its tests are declared now, for runners
// that select by line. Among namesakes of a file the closest one wins.
//
// A test that is not found is an error, unless discovery was incomplete: then it
// keeps its line, so that the run reports what is wrong with the file.
func Relocate(selected, current []Test, incomplete bool) ([]Test, error) {
	out := make([]Test, 0, len(selected))
	var missing []string
	for _, t := range selected {
		best, found := t, false
		for _, c := range current {
			if c.File == t.File && c.Name == t.Name && (!found || distance(c, t) < distance(best, t)) {
				best, found = c, true
			}
		}
		if !found && !incomplete {
			missing = append(missing, t.Name)
			continue
		}
		out = append(out, best)
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("no longer found, reload the tests: %s", strings.Join(missing, ", "))
	}
	return out, nil
}

func distance(a, b Test) int { return max(a.Line-b.Line, b.Line-a.Line) }
