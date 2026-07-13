package imports

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// outEdgesOfKind filters GetOutEdges for a specific edge kind.
func outEdgesOfKind(g graph_store.Store, fileID string, kind basetypes.EdgeKind) []*basetypes.Edge {
	var out []*basetypes.Edge
	for _, e := range g.GetOutEdges(fileID) {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

func TestAttributeNonGo_PythonPyPI(t *testing.T) {
	g := graph_memory.New()
	seedFile(g, "app/main.py", "python")
	e := seedExternalImport(g, "app/main.py", "requests")

	AttributeNonGoModuleImports(g)

	assert.Equal(t, "module::pypi:requests", e.To, "import edge should retarget onto KindModule")
	mod := g.GetNode("module::pypi:requests")
	require.NotNil(t, mod, "KindModule node should be materialised")
	assert.Equal(t, basetypes.KindModule, mod.Kind)
	assert.Equal(t, "pypi", mod.Meta["ecosystem"])

	depEdges := outEdgesOfKind(g, "app/main.py", basetypes.EdgeDependsOnModule)
	require.Len(t, depEdges, 1, "exactly one EdgeDependsOnModule per (file, module) pair")
	assert.Equal(t, "module::pypi:requests", depEdges[0].To)
}

func TestAttributeNonGo_PythonStdlibCollapsesToTopLevel(t *testing.T) {
	g := graph_memory.New()
	seedFile(g, "app/main.py", "python")
	e := seedExternalImport(g, "app/main.py", "os.path")

	AttributeNonGoModuleImports(g)

	assert.Equal(t, "module::python:std::os", e.To)
	mod := g.GetNode("module::python:std::os")
	require.NotNil(t, mod)
	assert.Equal(t, "python:stdlib", mod.Meta["ecosystem"])
	assert.Equal(t, "stdlib", mod.Meta["role"])
	// import_path keeps the original dotted form so consumers can
	// recover the sub-module reference.
	assert.Equal(t, "os.path", mod.Meta["import_path"])
}

func TestAttributeNonGo_PythonRelativeImportsSkipped(t *testing.T) {
	g := graph_memory.New()
	seedFile(g, "app/main.py", "python")
	e := seedExternalImport(g, "app/main.py", ".foo.bar")

	want := e.To
	AttributeNonGoModuleImports(g)

	assert.Equal(t, want, e.To, "relative import must remain unchanged")
	depEdges := outEdgesOfKind(g, "app/main.py", basetypes.EdgeDependsOnModule)
	assert.Empty(t, depEdges)
}

func TestAttributeNonGo_DartPackageURI(t *testing.T) {
	g := graph_memory.New()
	seedFile(g, "lib/main.dart", "dart")
	e := seedExternalImport(g, "lib/main.dart", "package:flutter/material.dart")

	AttributeNonGoModuleImports(g)

	assert.Equal(t, "module::pub:flutter", e.To, "package: URI maps to its top-level pub package")
	mod := g.GetNode("module::pub:flutter")
	require.NotNil(t, mod)
	assert.Equal(t, "pub", mod.Meta["ecosystem"])
}

func TestAttributeNonGo_DartCoreLibraryStdlib(t *testing.T) {
	g := graph_memory.New()
	seedFile(g, "lib/main.dart", "dart")
	e := seedExternalImport(g, "lib/main.dart", "dart:async")

	AttributeNonGoModuleImports(g)

	assert.Equal(t, "module::dart:std::async", e.To)
	mod := g.GetNode("module::dart:std::async")
	require.NotNil(t, mod)
	assert.Equal(t, "stdlib", mod.Meta["role"])
}

func TestAttributeNonGo_DartRelativeImportsSkipped(t *testing.T) {
	g := graph_memory.New()
	seedFile(g, "lib/main.dart", "dart")
	e := seedExternalImport(g, "lib/main.dart", "models/user.dart")

	want := e.To
	AttributeNonGoModuleImports(g)

	assert.Equal(t, want, e.To,
		"relative-path Dart imports stay external until layout-aware resolution lands")
}

func TestAttributeNonGo_OtherLanguagesUntouched(t *testing.T) {
	g := graph_memory.New()
	seedFile(g, "main.go", "go")
	e := seedExternalImport(g, "main.go", "github.com/foo/bar")

	want := e.To
	AttributeNonGoModuleImports(g)

	assert.Equal(t, want, e.To)
}

func TestAttributeNonGo_DeduplicatesAcrossManyImports(t *testing.T) {
	g := graph_memory.New()
	seedFile(g, "app/a.py", "python")
	for _, p := range []string{"numpy", "numpy.linalg", "numpy.random"} {
		seedExternalImport(g, "app/a.py", p)
	}

	AttributeNonGoModuleImports(g)

	mod := g.GetNode("module::pypi:numpy")
	require.NotNil(t, mod)
	deps := outEdgesOfKind(g, "app/a.py", basetypes.EdgeDependsOnModule)
	require.Len(t, deps, 1, "three sub-imports should collapse to one EdgeDependsOnModule")
	assert.Equal(t, "module::pypi:numpy", deps[0].To)
}

func TestAttributeNonGo_IdempotentOnSecondPass(t *testing.T) {
	g := graph_memory.New()
	seedFile(g, "app/main.py", "python")
	seedExternalImport(g, "app/main.py", "requests")

	AttributeNonGoModuleImports(g)
	AttributeNonGoModuleImports(g) // run again — must not duplicate.

	deps := outEdgesOfKind(g, "app/main.py", basetypes.EdgeDependsOnModule)
	require.Len(t, deps, 1, "second pass must not duplicate EdgeDependsOnModule")
}
