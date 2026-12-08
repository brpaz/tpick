package gotest

import (
	"go/ast"
	"go/token"
	"strconv"
	"strings"
	"unicode"
)

type subtest struct {
	// name is the path below the top level test, as "go test" reports it.
	name     string
	pos, end token.Pos
}

// scope is what a t.Run call can refer to.
type scope struct {
	// t is the name of the testing parameter in force.
	t      string
	tables map[string]*ast.CompositeLit
	ranges []*ast.RangeStmt
}

// subtests lists the subtests of fn that can be named from the source: literal
// names and the cases of table driven tests. Computed names are left out.
func subtests(file *ast.File, fn *ast.FuncDecl) []subtest {
	if len(fn.Type.Params.List[0].Names) == 0 || fn.Body == nil {
		return nil
	}
	s := scope{t: fn.Type.Params.List[0].Names[0].Name, tables: map[string]*ast.CompositeLit{}}
	for _, decl := range file.Decls {
		if gen, ok := decl.(*ast.GenDecl); ok {
			collectTables(gen, s.tables)
		}
	}
	collectTables(fn.Body, s.tables)

	var found []subtest
	seen := map[string]bool{}
	s.walk(fn.Body, "", func(t subtest) {
		if !seen[t.name] {
			seen[t.name] = true
			found = append(found, t)
		}
	})
	return found
}

// collectTables records the variables assigned a composite literal.
func collectTables(node ast.Node, into map[string]*ast.CompositeLit) {
	add := func(name ast.Expr, value ast.Expr) {
		ident, isIdent := name.(*ast.Ident)
		lit, isLit := value.(*ast.CompositeLit)
		if isIdent && isLit {
			into[ident.Name] = lit
		}
	}
	ast.Inspect(node, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for i := range min(len(n.Lhs), len(n.Rhs)) {
				add(n.Lhs[i], n.Rhs[i])
			}
		case *ast.ValueSpec:
			for i := range min(len(n.Names), len(n.Values)) {
				add(n.Names[i], n.Values[i])
			}
		}
		return true
	})
}

func (s scope) walk(node ast.Node, prefix string, emit func(subtest)) {
	ast.Inspect(node, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.RangeStmt:
			inner := s
			inner.ranges = append(append([]*ast.RangeStmt{}, s.ranges...), n)
			inner.walk(n.Body, prefix, emit)
			return false
		case *ast.CallExpr:
			body, param, ok := s.runCall(n)
			if !ok {
				return true
			}
			for _, found := range s.names(n) {
				found.name = prefix + rewrite(found.name)
				emit(found)
				inner := s
				inner.t, inner.ranges = param, nil
				inner.walk(body, found.name+"/", emit)
			}
			return false
		}
		return true
	})
}

// runCall matches t.Run(name, func(t *testing.T) {...}).
func (s scope) runCall(call *ast.CallExpr) (*ast.BlockStmt, string, bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Run" || len(call.Args) != 2 {
		return nil, "", false
	}
	if recv, ok := sel.X.(*ast.Ident); !ok || recv.Name != s.t {
		return nil, "", false
	}
	lit, ok := call.Args[1].(*ast.FuncLit)
	if !ok {
		// A named function: the subtest exists but its body is not followed.
		return &ast.BlockStmt{}, s.t, true
	}
	param := ""
	if params := lit.Type.Params.List; len(params) == 1 && len(params[0].Names) == 1 {
		param = params[0].Names[0].Name
	}
	return lit.Body, param, true
}

// names resolves the first argument of a t.Run call. Each name carries the
// source range that declares it: the table row, or the call itself.
func (s scope) names(call *ast.CallExpr) []subtest {
	arg := call.Args[0]
	if name, ok := stringValue(arg); ok {
		return []subtest{{name, call.Pos(), call.End()}}
	}

	variable, field := "", ""
	switch a := arg.(type) {
	case *ast.Ident:
		variable = a.Name
	case *ast.SelectorExpr:
		if x, ok := a.X.(*ast.Ident); ok {
			variable, field = x.Name, a.Sel.Name
		}
	}

	for i := len(s.ranges) - 1; i >= 0; i-- {
		loop := s.ranges[i]
		isKey, isValue := isNamed(loop.Key, variable), isNamed(loop.Value, variable)
		if !isKey && !isValue {
			continue
		}
		table, ok := loop.X.(*ast.CompositeLit)
		if ident, named := loop.X.(*ast.Ident); named {
			table, ok = s.tables[ident.Name]
		}
		if !ok {
			return nil
		}

		var found []subtest
		for _, row := range table.Elts {
			value := row
			if kv, ok := row.(*ast.KeyValueExpr); ok {
				value = kv.Value
				if isKey {
					value = kv.Key
				}
			}
			if field != "" {
				value = fieldValue(table.Type, value, field)
			}
			if name, ok := stringValue(value); ok {
				found = append(found, subtest{name, row.Pos(), row.End()})
			}
		}
		return found
	}
	return nil
}

func isNamed(expr ast.Expr, name string) bool {
	ident, ok := expr.(*ast.Ident)
	return ok && name != "" && ident.Name == name
}

// fieldValue returns the value of a struct field in a table row, written either
// by key or by position.
func fieldValue(tableType, row ast.Expr, field string) ast.Expr {
	if unary, ok := row.(*ast.UnaryExpr); ok {
		row = unary.X
	}
	lit, ok := row.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	for _, e := range lit.Elts {
		if kv, ok := e.(*ast.KeyValueExpr); ok && isNamed(kv.Key, field) {
			return kv.Value
		}
	}

	var elem ast.Expr
	switch t := tableType.(type) {
	case *ast.ArrayType:
		elem = t.Elt
	case *ast.MapType:
		elem = t.Value
	}
	structType, ok := elem.(*ast.StructType)
	if !ok {
		return nil
	}
	i := 0
	for _, f := range structType.Fields.List {
		for _, name := range f.Names {
			if name.Name == field && i < len(lit.Elts) {
				return lit.Elts[i]
			}
			i++
		}
	}
	return nil
}

func stringValue(expr ast.Expr) (string, bool) {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(lit.Value)
	return value, err == nil && value != ""
}

// rewrite applies the renaming "go test" does to subtest names.
func rewrite(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return '_'
		}
		return r
	}, name)
}
