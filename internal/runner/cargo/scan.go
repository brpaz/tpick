package cargo

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type found struct {
	name string
	file string
	line int
}

// literal matches what may contain braces or keywords without being code. Block
// comments are matched one nesting level deep.
var literal = regexp.MustCompile(`//[^\n]*` +
	`|/\*(?:[^*/]|\*+[^*/]|/+[^*/]|/\*(?s:.*?)\*/)*\*+/` +
	`|\br##"(?s:.*?)"##|\br#"(?s:.*?)"#|\br"[^"]*"` +
	`|"(?:\\(?s:.)|[^"\\])*"` +
	`|'(?:\\[^']+|[^'\\\n])'`)

var token = regexp.MustCompile(`#!?\[[^\[\]]*(?:\[[^\[\]]*\][^\[\]]*)*\]` +
	`|\bmod\s+(?:r#)?\w+\s*[{;]|\bfn\s+(?:r#)?\w+|[{}]`)

// testAttribute matches #[test] and its path forms, such as #[tokio::test].
var testAttribute = regexp.MustCompile(`^#\[\s*(?:\w+\s*::\s*)*test\s*(?:\(|\])`)

// scanTarget lists the tests of the crate rooted at source, following its
// module declarations.
func scanTarget(source string) ([]found, error) {
	return scanFile(source, filepath.Dir(source), nil)
}

// scanFile reads one file. dir is where its child modules live and modules is
// the path of the module it defines.
func scanFile(path, dir string, modules []string) ([]found, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	// Blanking keeps offsets, and therefore line numbers.
	code := literal.ReplaceAllStringFunc(string(data), func(s string) string {
		return strings.Map(func(r rune) rune {
			if r == '\n' {
				return r
			}
			return ' '
		}, s)
	})

	var tests []found
	var errs []error
	// blocks holds one entry per open brace: the module name, or "".
	var blocks []string
	attributeLine := 0

	inline := func() []string {
		var names []string
		for _, b := range blocks {
			if b != "" {
				names = append(names, b)
			}
		}
		return names
	}

	for _, at := range token.FindAllStringIndex(code, -1) {
		t := code[at[0]:at[1]]
		switch {
		case strings.HasPrefix(t, "#"):
			if testAttribute.MatchString(t) {
				attributeLine = 1 + strings.Count(code[:at[0]], "\n")
			}
		case t == "{":
			blocks = append(blocks, "")
		case t == "}":
			if len(blocks) > 0 {
				blocks = blocks[:len(blocks)-1]
			}
		case strings.HasPrefix(t, "fn"):
			if attributeLine > 0 {
				name := strings.TrimPrefix(strings.Fields(t)[1], "r#")
				full := append(append(append([]string{}, modules...), inline()...), name)
				tests = append(tests, found{strings.Join(full, "::"), path, attributeLine})
				attributeLine = 0
			}
		default: // mod name { or mod name;
			name := strings.TrimPrefix(strings.Fields(strings.TrimRight(t, "{; \t\r\n"))[1], "r#")
			if strings.HasSuffix(t, "{") {
				blocks = append(blocks, name)
				continue
			}
			base := filepath.Join(append([]string{dir}, inline()...)...)
			child := append(append(append([]string{}, modules...), inline()...), name)
			more, err := scanModule(base, name, child)
			tests = append(tests, more...)
			errs = append(errs, err)
		}
	}
	return tests, errors.Join(errs...)
}

// scanModule resolves "mod name;" to name.rs or name/mod.rs. A module found in
// neither, for example one using #[path], is skipped.
func scanModule(base, name string, modules []string) ([]found, error) {
	for _, path := range []string{filepath.Join(base, name+".rs"), filepath.Join(base, name, "mod.rs")} {
		if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		return scanFile(path, filepath.Join(base, name), modules)
	}
	return nil, nil
}
