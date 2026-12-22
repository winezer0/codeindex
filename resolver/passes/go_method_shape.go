package passes

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"

	"github.com/winezer0/parser/basetypes"
)

type goMethodShape struct {
	parameters []string
	results    []string
}

// goMethodSetMatches checks Go method declarations by their parameter and result shapes.
func goMethodSetMatches(index *relationshipIndex, implementationID, interfaceID string, interfaceMethods map[string]bool) bool {
	for name := range interfaceMethods {
		implementation := index.methodsByOwner[implementationID][name]
		declaration := index.methodsByOwner[interfaceID][name]
		if implementation == nil || declaration == nil {
			return false
		}
		implementationShape, implementationKnown := goMethodShapeOf(index, implementation.ID)
		declarationShape, declarationKnown := goMethodShapeOf(index, declaration.ID)
		if !implementationKnown || !declarationKnown || !equalGoMethodShape(implementationShape, declarationShape) {
			return false
		}
	}
	return true
}

// goMethodShapeOf parses and caches a Go method's parameter and result shape.
func goMethodShapeOf(index *relationshipIndex, methodID string) (goMethodShape, bool) {
	if parsed, exists := index.goMethodShapeKnown[methodID]; exists {
		return index.goMethodShapes[methodID], parsed
	}

	method := index.nodesByID[methodID]
	if method == nil || method.Meta == nil {
		index.goMethodShapeKnown[methodID] = false
		return goMethodShape{}, false
	}
	signature, valid := method.Meta[basetypes.MetaSignature].(string)
	if !valid || signature == "" {
		index.goMethodShapeKnown[methodID] = false
		return goMethodShape{}, false
	}

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "method.go", "package method\n"+signature, parser.AllErrors)
	if err != nil {
		index.goMethodShapeKnown[methodID] = false
		return goMethodShape{}, false
	}
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Recv == nil || function.Name == nil || function.Name.Name != method.Name {
			continue
		}
		shape, ok := goMethodShapeOfFunc(fset, function.Type)
		index.goMethodShapeKnown[methodID] = ok
		if ok {
			index.goMethodShapes[methodID] = shape
		}
		return shape, ok
	}

	index.goMethodShapeKnown[methodID] = false
	return goMethodShape{}, false
}

// goMethodShapeOfFunc converts parsed Go parameter and result lists into comparable shapes.
func goMethodShapeOfFunc(fset *token.FileSet, signature *ast.FuncType) (goMethodShape, bool) {
	parameters, ok := appendGoMethodFieldShape(nil, signature.Params, fset)
	if !ok {
		return goMethodShape{}, false
	}
	results, ok := appendGoMethodFieldShape(nil, signature.Results, fset)
	if !ok {
		return goMethodShape{}, false
	}
	return goMethodShape{parameters: parameters, results: results}, true
}

// equalGoMethodShape compares normalized Go parameters and results while ignoring names.
func equalGoMethodShape(left, right goMethodShape) bool {
	if len(left.parameters) != len(right.parameters) || len(left.results) != len(right.results) {
		return false
	}
	for i := range left.parameters {
		if left.parameters[i] != right.parameters[i] {
			return false
		}
	}
	for i := range left.results {
		if left.results[i] != right.results[i] {
			return false
		}
	}
	return true
}

// appendGoMethodFieldShape expands grouped names and preserves variadic parameter shape.
func appendGoMethodFieldShape(shape []string, fields *ast.FieldList, fset *token.FileSet) ([]string, bool) {
	if fields == nil {
		return shape, true
	}
	for _, field := range fields.List {
		var rendered bytes.Buffer
		if err := format.Node(&rendered, fset, field.Type); err != nil {
			return nil, false
		}
		count := len(field.Names)
		if count == 0 {
			count = 1
		}
		for i := 0; i < count; i++ {
			shape = append(shape, rendered.String())
		}
	}
	return shape, true
}
