package runtime

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// A Runtime is a value so that what one command sets on it -- that its expansion is not split, that
// it is a condition, its line's aliases -- is gone when that command returns. A method that sets
// such a field takes the Runtime by value, and sets it on its own copy.
//
// Most only read it, and take a pointer: it is 288 bytes, and copying it for each of them was a
// seventh of a loop's time and 200 KB of the binary. One of those that set a field would set its
// caller's, and nothing would say so. meantTo is the ones that are to.
func TestRuntime_whatTakesAPointerSetsNoFieldOfIt(t *testing.T) {
	const session, start = "the session's own Runtime, from one line to the next", "a Runtime being made"
	meantTo := map[string]string{
		"RunInteractive": session, "ParseSessionInput": session, "ReportInteractiveParseError": session,
		"CloseInteractive": session, "RunKeyCommand": session, "MarkSession": session, "endSession": session, "sayHints": session,
		"SetScriptFile": start, "restoreJobState": start,
		"shadowArray": "a command's own, which its caller made for it",
	}
	files := token.NewFileSet()
	var parsed []*ast.File
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if name := entry.Name(); strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
			file, err := parser.ParseFile(files, name, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			parsed = append(parsed, file)
		}
	}
	// held is the struct's own fields, and whether each holds what is in it rather than leading there.
	held := map[string]bool{}
	for _, file := range parsed {
		ast.Inspect(file, func(node ast.Node) bool {
			declared, ok := node.(*ast.TypeSpec)
			if !ok || declared.Name.Name != "Runtime" {
				return true
			}
			for _, field := range declared.Type.(*ast.StructType).Fields.List {
				inside := false
				switch field.Type.(type) {
				case *ast.Ident, *ast.SelectorExpr:
					inside = true
				}
				for _, name := range field.Names {
					held[name.Name] = inside
				}
			}
			return false
		})
	}
	if len(held) < 20 {
		t.Fatalf("found %d fields of Runtime, so this looked at the wrong thing", len(held))
	}
	methods := 0
	for _, file := range parsed {
		for _, declaration := range file.Decls {
			method, ok := declaration.(*ast.FuncDecl)
			if !ok || method.Recv == nil || len(method.Recv.List[0].Names) == 0 {
				continue
			}
			pointer, ok := method.Recv.List[0].Type.(*ast.StarExpr)
			if !ok {
				continue
			}
			if named, ok := pointer.X.(*ast.Ident); !ok || named.Name != "Runtime" {
				continue
			}
			methods++
			receiver := method.Recv.List[0].Names[0].Name
			// set is the field of the receiver that assigning to target sets, or "".
			var set func(target ast.Expr, whole bool) string
			set = func(target ast.Expr, whole bool) string {
				switch value := target.(type) {
				case *ast.StarExpr:
					if name, ok := value.X.(*ast.Ident); ok && name.Name == receiver {
						return "all of it"
					}
				case *ast.SelectorExpr:
					if name, ok := value.X.(*ast.Ident); ok && name.Name == receiver {
						if inside, own := held[value.Sel.Name]; own && (whole || inside) {
							return value.Sel.Name
						}
						return ""
					}
					return set(value.X, false)
				}
				return ""
			}
			report := func(target ast.Expr) {
				if field := set(target, true); field != "" && meantTo[method.Name.Name] == "" {
					t.Errorf("%s: %s takes a *Runtime and sets %s on it, which is its caller's; take a Runtime, or say above why the caller is to have it",
						files.Position(target.Pos()), method.Name.Name, field)
				}
			}
			ast.Inspect(method.Body, func(node ast.Node) bool {
				switch statement := node.(type) {
				case *ast.AssignStmt:
					for _, target := range statement.Lhs {
						report(target)
					}
				case *ast.IncDecStmt:
					report(statement.X)
				}
				return true
			})
		}
	}
	if methods < 600 {
		t.Fatalf("found %d methods that take a *Runtime, so this looked at the wrong thing", methods)
	}
}
