package indexer

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/enrich/tsaliaslink"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

// TestPhase0PreLoadsTsAlias verifies that Phase 0 preloads the tsalias collection into the cache.
func TestPhase0PreLoadsTsAlias(t *testing.T) {
	dir := t.TempDir()

	writeFileInternal(t, dir, "tsconfig.json", `{
		"compilerOptions": {
			"baseUrl": "./src",
			"paths": {
				"@/*": ["lib/*"]
			}
		}
	}`)
	writeFileInternal(t, dir, "src/lib/helper.ts", `export function helper() { return 1 }`)

	g := graph_memory.New()
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()

	idx, err := New(g, reg, DefaultConfig(), zap.NewNop())
	require.NoError(t, err)

	// Phase 0 should preload the tsalias collection
	idx.Phase0PreScan(dir)

	// Verify cache is populated
	require.NotNil(t, idx.prectx)
	coll := idx.prectx.TSAliasCache.LoadCollection(idx.prectx.Repo.RepoPrefix, dir)
	require.NotNil(t, coll, "Phase 0 should have pre-loaded tsalias collection")
	assert.Greater(t, len(coll.Maps()), 0, "should have at least one alias map scope")

	// Verify Phase 0's loading can be reused in Phase 2 (cache hit)
	coll2 := idx.prectx.TSAliasCache.LoadCollection(idx.prectx.Repo.RepoPrefix, dir)
	assert.Same(t, coll, coll2, "Phase 2 should use cached collection from Phase 0")
}

// TestResolveTsAlias_EdgeRewrite verifies that alias resolution correctly rewrites edge targets.
func TestResolveTsAlias_EdgeRewrite(t *testing.T) {
	dir := t.TempDir()

	writeFileInternal(t, dir, "tsconfig.json", `{
		"compilerOptions": {
			"baseUrl": ".",
			"paths": {
				"@/*": ["src/*"]
			}
		}
	}`)
	writeFileInternal(t, dir, "src/lib/helper.ts", `export function helper() { return 1 }`)

	g := graph_memory.New()
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()

	idx, err := New(g, reg, DefaultConfig(), zap.NewNop())
	require.NoError(t, err)
	idx.rootPath = dir

	// Phase 0: preload
	idx.Phase0PreScan(dir)
	prefix := idx.prectx.Repo.RepoPrefix

	// Manually construct Phase 1 output: file nodes + unresolved import edge
	fileMain := &basetypes.Node{ID: prefix + "/src/main.ts", Kind: basetypes.KindFile, Name: "main.ts", FilePath: prefix + "/src/main.ts", Language: "typescript"}
	fileHelper := &basetypes.Node{ID: prefix + "/src/lib/helper.ts", Kind: basetypes.KindFile, Name: "helper.ts", FilePath: prefix + "/src/lib/helper.ts", Language: "typescript"}
	fnMain := &basetypes.Node{ID: prefix + "/src/main.ts::main", Kind: basetypes.KindFunction, Name: "main", FilePath: prefix + "/src/main.ts", Language: "typescript"}
	// Simulate canonical unresolved import targets produced by the parser.
	edge1 := &basetypes.Edge{From: prefix + "/src/main.ts::main", To: basetypes.ToNode{NodeKind: basetypes.KindImport, Name: "@/lib/helper", PkgName: "@/lib/helper"}.ToNodeID(), Kind: basetypes.EdgeImports, SourceFile: prefix + "/src/main.ts", Line: 1}
	edge2 := &basetypes.Edge{From: prefix + "/src/main.ts::main", To: basetypes.ToNode{NodeKind: basetypes.KindImport, Name: "@/deep/util", PkgName: "@/deep/util"}.ToNodeID(), Kind: basetypes.EdgeImports, SourceFile: prefix + "/src/main.ts", Line: 3}

	g.AddNodeContext(context.Background(), fileMain)
	g.AddNodeContext(context.Background(), fileHelper)
	g.AddNodeContext(context.Background(), fnMain)
	g.AddEdgeContext(context.Background(), edge1)
	g.AddEdgeContext(context.Background(), edge2)

	// Phase 2: TS alias resolution
	_, err = tsaliaslink.Resolve(tsaliaslink.Input{
		Context:    context.Background(),
		Graph:      idx.graph,
		Cache:      idx.prectx.TSAliasCache,
		RepoPrefix: idx.prectx.Repo.RepoPrefix,
		RootPath:   idx.prectx.Repo.RootPath,
		Logger:     idx.logger,
	})
	require.NoError(t, err)

	// Verify edge1 (@/lib/helper) is resolved to the src/lib/helper.ts file node
	resolved := false
	for _, e := range graph_testutil.OutEdges(t, context.Background(), g, prefix+"/src/main.ts::main") {
		target := graph_testutil.Node(t, context.Background(), g, e.To)
		if target != nil && target.FilePath == prefix+"/src/lib/helper.ts" {
			resolved = true
			assert.Equal(t, basetypes.OriginASTResolved, e.Origin, "alias resolution should be AST-resolved")
			break
		}
	}
	assert.True(t, resolved, "@/lib/helper should resolve to src/lib/helper.ts")
}

func writeFileInternal(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}
