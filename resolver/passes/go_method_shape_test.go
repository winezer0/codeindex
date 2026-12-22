package passes

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestGoMethodShapeOfFuncNormalizesNamesAndPreservesVariadicAndResultTypes checks syntax-level method shape equality.
func TestGoMethodShapeOfFuncNormalizesNamesAndPreservesVariadicAndResultTypes(t *testing.T) {
	parseShape := func(source string) goMethodShape {
		t.Helper()
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "method.go", "package method\n"+source, parser.AllErrors)
		require.NoError(t, err)
		declaration, ok := file.Decls[0].(*ast.FuncDecl)
		require.True(t, ok)
		shape, ok := goMethodShapeOfFunc(fset, declaration.Type)
		require.True(t, ok)
		return shape
	}

	implementation := parseShape("func (Receiver) Apply(first, second string, items ...int) (ok bool, failure error)")
	contract := parseShape("func (Other) Apply(left, right string, values ...int) (result bool, err error)")
	wrongVariadic := parseShape("func (Other) Apply(left, right string, values []int) (result bool, err error)")
	wrongResult := parseShape("func (Other) Apply(left, right string, values ...int) (result bool, err string)")

	require.True(t, equalGoMethodShape(implementation, contract), "parameter and result names do not affect method identity")
	require.False(t, equalGoMethodShape(implementation, wrongVariadic), "variadic and slice parameters have different method shapes")
	require.False(t, equalGoMethodShape(implementation, wrongResult), "result types are part of method identity")
	require.Equal(t, []string{"string", "string", "...int"}, implementation.parameters)
	require.Equal(t, []string{"bool", "error"}, implementation.results)
}

// TestGoMethodShapeOfCachesInvalidSignatures checks conservative handling and negative caching.
func TestGoMethodShapeOfCachesInvalidSignatures(t *testing.T) {
	index := relationshipIndex{
		nodesByID:          map[string]*basetypes.Node{"invalid": {ID: "invalid", Name: "Run", Meta: map[string]any{basetypes.MetaSignature: "not a Go method"}}},
		goMethodShapes:     map[string]goMethodShape{},
		goMethodShapeKnown: map[string]bool{},
	}
	_, ok := goMethodShapeOf(&index, "invalid")
	require.False(t, ok)
	index.nodesByID["invalid"].Meta[basetypes.MetaSignature] = "func (Runner) Run()"
	_, ok = goMethodShapeOf(&index, "invalid")
	require.False(t, ok, "the relationship index caches the first parse result for the snapshot")
	_, ok = goMethodShapeOf(&index, "missing")
	require.False(t, ok)
}

// TestGoMethodShapeOfFuncRejectsInvalidFieldNodes checks invalid AST fields fail conservatively.
func TestGoMethodShapeOfFuncRejectsInvalidFieldNodes(t *testing.T) {
	invalidField := &ast.FieldList{List: []*ast.Field{{}}}
	_, ok := goMethodShapeOfFunc(token.NewFileSet(), &ast.FuncType{Params: invalidField})
	require.False(t, ok, "a parameter without a type is not a usable method shape")

	_, ok = goMethodShapeOfFunc(token.NewFileSet(), &ast.FuncType{
		Params:  &ast.FieldList{},
		Results: invalidField,
	})
	require.False(t, ok, "a result without a type is not a usable method shape")
}
