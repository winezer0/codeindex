package importlink

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestResolveFileImportsKeepsMultiFileNamespaceAsModule verifies that multi-file namespaces do not arbitrarily link a single file.
func TestResolveFileImportsKeepsMultiFileNamespaceAsModule(t *testing.T) {
	store := graph_memory.New()
	store.AddNode(&basetypes.Node{ID: "pkg_a/common/file.go", Kind: basetypes.KindFile, FilePath: "pkg_a/common/file.go"})
	store.AddNode(&basetypes.Node{ID: "pkg_b/common/file.go", Kind: basetypes.KindFile, FilePath: "pkg_b/common/file.go"})
	edge := &basetypes.Edge{
		From:   "caller.go",
		To:     basetypes.ToNode{NodeKind: basetypes.KindImport, Name: "common", IsResolved: false}.ToNodeID(),
		Kind:   basetypes.EdgeImports,
		Source: basetypes.SourceLocal,
	}
	store.AddEdge(edge)

	fileResolved := ResolveFileImports(store)
	moduleResolved := ResolveExternalImports(store)

	assert.Equal(t, 0, fileResolved)
	assert.Equal(t, 1, moduleResolved)
	assert.Equal(t, basetypes.KindModule, basetypes.ParseToNode(edge.To).NodeKind)
	assert.Equal(t, basetypes.SourceLocal, edge.Source)
	assert.Equal(t, basetypes.SourceLocal, store.GetNode(edge.To).Source)
	assert.NotContains(t, edge.Meta, basetypes.MetaResolverReason)
}

// TestResolveFileImportsPrefersLocalHeaderBeforeExternal verifies that local headers take precedence over external materialization.
func TestResolveFileImportsPrefersLocalHeaderBeforeExternal(t *testing.T) {
	store := graph_memory.New()
	store.AddNode(&basetypes.Node{
		ID:       "include/foo.h",
		Kind:     basetypes.KindFile,
		FilePath: "include/foo.h",
		Language: "c",
	})
	edge := &basetypes.Edge{
		From:       "src/main.c::main",
		To:         basetypes.ToNode{NodeKind: basetypes.KindImport, Name: "include/foo", Language: "c", IsResolved: false}.ToNodeID(),
		Kind:       basetypes.EdgeImports,
		Source:     basetypes.SourceImport,
		SourceFile: "src/main.c",
	}
	store.AddEdge(edge)

	fileResolved := ResolveFileImports(store)
	externalResolved := ResolveExternalImports(store)

	assert.Equal(t, 1, fileResolved)
	assert.Equal(t, 0, externalResolved)
	assert.Equal(t, "include/foo.h", edge.To)
	assert.Equal(t, basetypes.OriginASTResolved, edge.Origin)
	assert.NotEqual(t, basetypes.SourceDep, edge.Source)
}

// TestResolveFileImportsResolvesBareHeaderRelativeToSource verifies that local headers without directory prefix are resolved relative to the source file directory.
func TestResolveFileImportsResolvesBareHeaderRelativeToSource(t *testing.T) {
	store := graph_memory.New()
	store.AddNode(&basetypes.Node{ID: "src/handler.h", Kind: basetypes.KindFile, FilePath: "src/handler.h"})
	store.AddNode(&basetypes.Node{ID: "other/handler.h", Kind: basetypes.KindFile, FilePath: "other/handler.h"})
	edge := &basetypes.Edge{
		From:       "src/handler.cpp",
		To:         basetypes.ToNode{NodeKind: basetypes.KindImport, PkgName: "handler.h", Name: "handler.h", IsResolved: false}.ToNodeID(),
		Kind:       basetypes.EdgeImports,
		Source:     basetypes.SourceLocal,
		SourceFile: "src/handler.cpp",
	}
	store.AddEdge(edge)

	resolved := ResolveFileImports(store)

	assert.Equal(t, 1, resolved)
	assert.Equal(t, "src/handler.h", edge.To)
	assert.NotContains(t, edge.Meta, basetypes.MetaResolverReason)
}

// TestResolveFileImportsResolvesRootRelativeModule verifies that dot-relative imports from root directory files can link to target files.
func TestResolveFileImportsResolvesRootRelativeModule(t *testing.T) {
	store := graph_memory.New()
	store.AddNode(&basetypes.Node{ID: "service.ts", Kind: basetypes.KindFile, FilePath: "service.ts"})
	edge := &basetypes.Edge{
		From:       "main.ts",
		To:         basetypes.ToNode{NodeKind: basetypes.KindImport, PkgName: "./service", Name: "execute", IsResolved: false}.ToNodeID(),
		Kind:       basetypes.EdgeImports,
		Source:     basetypes.SourceLocal,
		SourceFile: "main.ts",
	}
	store.AddEdge(edge)

	resolved := ResolveFileImports(store)

	assert.Equal(t, 1, resolved)
	assert.Equal(t, "service.ts", edge.To)
}
