package resolver

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestBuildReachabilityIndexExpandsLocalModule verifies that local namespace modules make their directories visible to importers.
func TestBuildReachabilityIndexExpandsLocalModule(t *testing.T) {
	store := graph_memory.New()
	store.AddNode(&basetypes.Node{ID: "caller", Kind: basetypes.KindFile, FilePath: "src/main.cs"})
	store.AddNode(&basetypes.Node{ID: "member", Kind: basetypes.KindFile, FilePath: "common/member.cs"})
	store.AddNode(&basetypes.Node{ID: "common-module", Kind: basetypes.KindModule, PkgName: "common", Source: basetypes.SourceLocal})
	store.AddEdge(&basetypes.Edge{
		From: "caller", To: "common-module", Kind: basetypes.EdgeImports,
		Source: basetypes.SourceLocal, SourceFile: "src/main.cs",
	})

	ctx := buildResolverContext(store)

	_, reachable := ctx.reachableDirsByFile["src/main.cs"]["common"]
	assert.True(t, reachable)
}

// TestBuildReachabilityIndexExpandsLocalMissModule 验证本地未命中模块仍提供目录可达性，入参为测试上下文，返回值为空。
func TestBuildReachabilityIndexExpandsLocalMissModule(t *testing.T) {
	store := graph_memory.New()
	store.AddNode(&basetypes.Node{ID: "caller", Kind: basetypes.KindFile, FilePath: "src/main.cs"})
	store.AddNode(&basetypes.Node{ID: "member", Kind: basetypes.KindFile, FilePath: "common/member.cs"})
	module := basetypes.ToNode{
		NodeKind: basetypes.KindModule, Name: "common", PkgName: "common", ImportType: basetypes.ImportTypePackage, IsResolved: true,
	}
	store.AddNode(&basetypes.Node{ID: module.ToNodeID(), Kind: basetypes.KindModule, PkgName: "common", Source: basetypes.SourceMiss})
	store.AddEdge(&basetypes.Edge{
		From: "caller", To: module.ToNodeID(), Kind: basetypes.EdgeImports,
		Source: basetypes.SourceMiss, SourceFile: "src/main.cs",
	})

	ctx := buildResolverContext(store)

	_, reachable := ctx.reachableDirsByFile["src/main.cs"]["common"]
	assert.True(t, reachable)
}

// TestBuildReachabilityIndexNormalizesImportedDirectory verifies that imported directory keys use forward slashes uniformly across platforms.
func TestBuildReachabilityIndexNormalizesImportedDirectory(t *testing.T) {
	store := graph_memory.New()
	store.AddNode(&basetypes.Node{ID: "caller", Kind: basetypes.KindFile, FilePath: "cmd/main.go"})
	store.AddNode(&basetypes.Node{ID: "service", Kind: basetypes.KindFile, FilePath: "internal/service/service.go"})
	store.AddEdge(&basetypes.Edge{
		From: "caller", To: "service", Kind: basetypes.EdgeImports,
		Source: basetypes.SourceImport, SourceFile: "cmd/main.go",
	})

	ctx := buildResolverContext(store)

	_, reachable := ctx.reachableDirsByFile["cmd/main.go"]["internal/service"]
	assert.True(t, reachable)
}

// TestBuildReachabilityIndexRecordsImportedSymbolAlias verifies that imported symbol aliases can restore original names.
func TestBuildReachabilityIndexRecordsImportedSymbolAlias(t *testing.T) {
	store := graph_memory.New()
	store.AddNode(&basetypes.Node{ID: "service-file", Kind: basetypes.KindFile, FilePath: "service.ts"})
	store.AddEdge(&basetypes.Edge{
		Kind: basetypes.EdgeImports, SourceFile: "main.ts", Alias: "runService", To: "service-file",
		Source: basetypes.SourceDep,
		Meta: map[string]any{
			basetypes.MetaImportedName: "execute",
			basetypes.MetaImportPath:   "external-sdk",
		},
	})

	ctx := buildResolverContext(store)

	got, ok := ctx.importedSymbol("main.ts", "runService")
	assert.True(t, ok)
	assert.Equal(t, importedSymbol{
		name:         "execute",
		importPath:   "external-sdk",
		source:       basetypes.SourceDep,
		targetFileID: "service-file",
	}, got)
	_, ok = ctx.importedSymbol("main.ts", "other")
	assert.False(t, ok)
}

// TestImportBindingMapAcceptsJSONShape verifies that binding maps read from SQLite JSON can be restored.
func TestImportBindingMapAcceptsJSONShape(t *testing.T) {
	got := importBindingMap(map[string]any{"runService": "execute", "invalid": 1})

	assert.Equal(t, map[string]string{"runService": "execute"}, got)
}
