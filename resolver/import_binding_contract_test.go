package resolver_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestResolverDoesNotReadImportEdgesAsSemanticInput guards the binding authority boundary.
func TestResolverDoesNotReadImportEdgesAsSemanticInput(t *testing.T) {
	root := "."
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, parseErr := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if parseErr != nil {
			return parseErr
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || (selector.Sel.Name != "ReadEdgesByKindStrict" && selector.Sel.Name != "QueryEdgesContext") {
				return true
			}
			for _, arg := range call.Args {
				ast.Inspect(arg, func(child ast.Node) bool {
					value, ok := child.(*ast.SelectorExpr)
					if ok && (value.Sel.Name == "EdgeImports" || value.Sel.Name == "EdgeReExports") {
						t.Errorf("semantic import projection read remains in %s", path)
						return false
					}
					return true
				})
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
