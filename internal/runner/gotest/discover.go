package gotest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/brpaz/tpick/internal/runner"
	"github.com/brpaz/tpick/internal/runner/proc"
)

type listedPackage struct {
	Dir          string
	ImportPath   string
	TestGoFiles  []string
	XTestGoFiles []string
	Error        *struct{ Err string }
}

// Discover parses the test files reported by "go list", which honours build
// constraints without compiling the packages.
func (a *Adapter) Discover(ctx context.Context, root string) ([]runner.Test, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	// go list reports resolved directories.
	if root, err = filepath.EvalSymlinks(root); err != nil {
		return nil, err
	}

	list := slices.Concat([]string{"list", "-e", "-json=Dir,ImportPath,TestGoFiles,XTestGoFiles,Error"}, buildTags(a.args), []string{"./..."})
	out, err := proc.Output(goCommand(ctx, root, list...))
	if err != nil {
		return nil, proc.Error("go list", err)
	}

	var tests []runner.Test
	var errs []error
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var pkg listedPackage
		if err := dec.Decode(&pkg); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, fmt.Errorf("decode go list output: %w", err)
		}
		if pkg.Error != nil {
			errs = append(errs, fmt.Errorf("%s: %s", pkg.ImportPath, pkg.Error.Err))
		}

		for _, name := range slices.Concat(pkg.TestGoFiles, pkg.XTestGoFiles) {
			found, err := parseFile(root, filepath.Join(pkg.Dir, name), pkg.ImportPath)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			tests = append(tests, found...)
		}
	}

	return tests, errors.Join(errs...)
}

// buildTags returns the -tags arguments, which decide the files that exist.
func buildTags(args []string) []string {
	var tags []string
	for i, arg := range args {
		name, _, hasValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if name != "tags" || !strings.HasPrefix(arg, "-") {
			continue
		}
		tags = append(tags, arg)
		if !hasValue && i+1 < len(args) {
			tags = append(tags, args[i+1])
		}
	}
	return tags
}

func parseFile(root, path, pkg string) ([]runner.Test, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return nil, err
	}

	// "go test" only runs examples that declare their output.
	examples := map[string]bool{}
	for _, e := range doc.Examples(file) {
		if e.Output != "" || e.EmptyOutput {
			examples["Example"+e.Name] = true
		}
	}

	var tests []runner.Test
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil {
			continue
		}
		name := fn.Name.Name
		if !examples[name] && !isTestFunc(fn, "Test", "T") && !isTestFunc(fn, "Fuzz", "F") {
			continue
		}
		test := func(name string, pos, end token.Pos) runner.Test {
			return runner.Test{
				Name:    name,
				Package: pkg,
				File:    rel,
				Line:    fset.Position(pos).Line,
				End:     fset.Position(end).Line,
			}
		}
		tests = append(tests, test(name, fn.Pos(), fn.End()))

		if isTestFunc(fn, "Test", "T") {
			for _, sub := range subtests(file, fn) {
				tests = append(tests, test(name+"/"+sub.name, sub.pos, sub.end))
			}
		}
	}
	return tests, nil
}

// isTestFunc reports whether fn looks like "func PrefixXxx(*testing.param)".
func isTestFunc(fn *ast.FuncDecl, prefix, param string) bool {
	rest, ok := strings.CutPrefix(fn.Name.Name, prefix)
	if !ok {
		return false
	}
	if r, _ := utf8.DecodeRuneInString(rest); unicode.IsLower(r) {
		return false
	}

	params := fn.Type.Params.List
	if len(params) != 1 || len(params[0].Names) > 1 {
		return false
	}
	star, ok := params[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == param
}
