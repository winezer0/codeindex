package importlink

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestResolveFileImportsAmbiguousFallbackRecordsCandidates 验证 importlink 兜底记录候选元数据。
func TestResolveFileImportsAmbiguousFallbackRecordsCandidates(t *testing.T) {
	store := graph_memory.New()
	store.AddNode(&basetypes.Node{ID: "pkg_a/common/file.go", Kind: basetypes.KindFile, FilePath: "pkg_a/common/file.go"})
	store.AddNode(&basetypes.Node{ID: "pkg_b/common/file.go", Kind: basetypes.KindFile, FilePath: "pkg_b/common/file.go"})
	edge := &basetypes.Edge{
		From: "caller.go",
		To:   basetypes.ToNode{NodeKind: basetypes.KindImport, Name: "common", IsResolved: false}.ToNodeID(),
		Kind: basetypes.EdgeImports,
	}
	store.AddEdge(edge)

	resolved := ResolveFileImports(store)

	assert.Equal(t, 1, resolved)
	assert.Contains(t, []string{"pkg_a/common/file.go", "pkg_b/common/file.go"}, edge.To)
	assert.Equal(t, 2, edge.Meta[basetypes.MetaCandidateCount])
	assert.Equal(t, []string{"pkg_a/common/file.go", "pkg_b/common/file.go"}, edge.Meta[basetypes.MetaCandidateIDs])
	assert.Equal(t, basetypes.ResolverReasonAmbiguousFallback, edge.Meta[basetypes.MetaResolverReason])
}

// TestResolveFileImportsPrefersLocalHeaderBeforeExternal 验证本地头文件优先于 external 物化。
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
