package imports

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// seedFile adds a KindFile node with the given language to the graph.
func seedFile(g graph_store.Store, fileID, language string) {
	g.AddNode(&basetypes.Node{
		ID: fileID, Kind: basetypes.KindFile, Name: fileID,
		FilePath: fileID, Language: language,
	})
}

// seedExternalImport drops in an EdgeImports edge with a unified-format
// external target.
func seedExternalImport(g graph_store.Store, fileID, importPath string) *basetypes.Edge {
	e := &basetypes.Edge{
		From: fileID,
		To: basetypes.ToNode{
			NodeKind:   basetypes.KindImport,
			Name:       importPath,
			PkgName:    importPath,
			Source:     basetypes.SourceExt,
			IsResolved: true,
		}.ToString(),
		Kind:       basetypes.EdgeImports,
		SourceFile: fileID,
		Line:       1,
	}
	g.AddEdge(e)
	return e
}

func TestResolveRelativeImports_PythonStemMatchesModuleFile(t *testing.T) {
	g := graph_memory.New()
	seedFile(g, "app/main.py", "python")
	seedFile(g, "app/util.py", "python")
	e := seedExternalImport(g, "app/main.py", "app/util")

	ResolveRelativeImports(g)

	assert.Equal(t, "app/util.py", e.To, "stem must resolve to module file ID")
}

func TestResolveRelativeImports_PythonStemMatchesPackageInit(t *testing.T) {
	g := graph_memory.New()
	seedFile(g, "app/main.py", "python")
	seedFile(g, "app/sub/__init__.py", "python")
	e := seedExternalImport(g, "app/main.py", "app/sub")

	ResolveRelativeImports(g)

	assert.Equal(t, "app/sub/__init__.py", e.To)
}

func TestResolveRelativeImports_PythonStemUnresolvedStaysExternal(t *testing.T) {
	g := graph_memory.New()
	seedFile(g, "app/main.py", "python")
	e := seedExternalImport(g, "app/main.py", "app/missing")

	want := e.To
	ResolveRelativeImports(g)

	assert.Equal(t, want, e.To, "unresolvable stem must stay external")
}

func TestResolveRelativeImports_DartRelativeJoinsAgainstImportingDir(t *testing.T) {
	g := graph_memory.New()
	seedFile(g, "lib/main.dart", "dart")
	seedFile(g, "lib/models/user.dart", "dart")
	e := seedExternalImport(g, "lib/main.dart", "models/user.dart")

	ResolveRelativeImports(g)

	assert.Equal(t, "lib/models/user.dart", e.To)
}

func TestResolveRelativeImports_DartRelativeWithParentSegments(t *testing.T) {
	g := graph_memory.New()
	seedFile(g, "lib/feature/main.dart", "dart")
	seedFile(g, "lib/shared/util.dart", "dart")
	e := seedExternalImport(g, "lib/feature/main.dart", "../shared/util.dart")

	ResolveRelativeImports(g)

	assert.Equal(t, "lib/shared/util.dart", e.To)
}

func TestResolveRelativeImports_DartLeavesPackageURIsAlone(t *testing.T) {
	g := graph_memory.New()
	seedFile(g, "lib/main.dart", "dart")
	e := seedExternalImport(g, "lib/main.dart", "package:flutter/material.dart")

	want := e.To
	ResolveRelativeImports(g)

	assert.Equal(t, want, e.To,
		"package: URIs are owned by the module-attribution pass, not this one")
}

func TestResolveRelativeImports_DartLeavesCoreLibraryAlone(t *testing.T) {
	g := graph_memory.New()
	seedFile(g, "lib/main.dart", "dart")
	e := seedExternalImport(g, "lib/main.dart", "dart:async")

	want := e.To
	ResolveRelativeImports(g)

	assert.Equal(t, want, e.To,
		"dart: URIs are owned by the module-attribution pass, not this one")
}

func TestResolveRelativeImports_PythonAbsolutePathUnchanged(t *testing.T) {
	g := graph_memory.New()
	seedFile(g, "app/main.py", "python")
	e := seedExternalImport(g, "app/main.py", "numpy.array")

	want := e.To
	ResolveRelativeImports(g)

	assert.Equal(t, want, e.To)
}

func TestResolveRelativeImports_DartRelativeUnresolvedStaysExternal(t *testing.T) {
	g := graph_memory.New()
	seedFile(g, "lib/main.dart", "dart")
	e := seedExternalImport(g, "lib/main.dart", "models/user.dart")

	want := e.To
	ResolveRelativeImports(g)

	assert.Equal(t, want, e.To,
		"with no target file in the graph, the edge stays external")
}

func TestResolveRelativeImports_DartEscapesRepoRoot(t *testing.T) {
	g := graph_memory.New()
	seedFile(g, "main.dart", "dart")
	e := seedExternalImport(g, "main.dart", "../escape.dart")

	want := e.To
	ResolveRelativeImports(g)

	assert.Equal(t, want, e.To,
		"path walks above the repo root must not silently resolve")
}

func TestJoinRelativePath_VariousShapes(t *testing.T) {
	cases := []struct {
		dir  string
		rel  string
		want string
	}{
		{"lib", "models/user.dart", "lib/models/user.dart"},
		{"lib/feature", "../shared/util.dart", "lib/shared/util.dart"},
		{"lib", "./util.dart", "lib/util.dart"},
		{"lib/a/b", "../../c.dart", "lib/c.dart"},
		{"", "x.dart", "x.dart"},
		{"a", "../../escape.dart", ""},
		{"a/b/c", "../../../d.dart", "d.dart"},
		{"a/b/c", "../../../../d.dart", ""},
	}
	for _, c := range cases {
		got := JoinRelativePath(c.dir, c.rel)
		require.Equal(t, c.want, got, "dir=%q rel=%q", c.dir, c.rel)
	}
}
