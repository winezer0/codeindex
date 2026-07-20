package indexer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/enrich/tsaliaslink"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

// TestPhase0PreLoadsTsAlias 验证 Phase 0 预加载 tsalias collection 到缓存。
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

	// Phase 0 应该预加载 tsalias collection
	idx.Phase0PreScan(dir)

	// 验证缓存已填充
	require.NotNil(t, idx.prectx)
	coll := idx.prectx.TSAliasCache.LoadCollection(idx.prectx.Repo.RepoPrefix, dir)
	require.NotNil(t, coll, "Phase 0 should have pre-loaded tsalias collection")
	assert.Greater(t, len(coll.Maps()), 0, "should have at least one alias map scope")

	// 验证 Phase 0 的加载在 Phase 2 中可被复用（缓存命中）
	coll2 := idx.prectx.TSAliasCache.LoadCollection(idx.prectx.Repo.RepoPrefix, dir)
	assert.Same(t, coll, coll2, "Phase 2 should use cached collection from Phase 0")
}

// TestResolveTsAlias_EdgeRewrite 验证别名解析正确重写边目标。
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

	// Phase 0: 预加载
	idx.Phase0PreScan(dir)
	prefix := idx.prectx.Repo.RepoPrefix

	// 手动构造 Phase 1 产出：file nodes + unresolved import edge
	fileMain := &basetypes.Node{ID: prefix + "/src/main.ts", Kind: basetypes.KindFile, Name: "main.ts", FilePath: prefix + "/src/main.ts", Language: "typescript"}
	fileHelper := &basetypes.Node{ID: prefix + "/src/lib/helper.ts", Kind: basetypes.KindFile, Name: "helper.ts", FilePath: prefix + "/src/lib/helper.ts", Language: "typescript"}
	fnMain := &basetypes.Node{ID: prefix + "/src/main.ts::main", Kind: basetypes.KindFunction, Name: "main", FilePath: prefix + "/src/main.ts", Language: "typescript"}
	// 模拟 parser 产生的不同 UNRS 格式
	edge1 := &basetypes.Edge{From: prefix + "/src/main.ts::main", To: "UNRS::import:@/lib/helper", Kind: basetypes.EdgeImports, SourceFile: prefix + "/src/main.ts", Line: 1}
	edge2 := &basetypes.Edge{From: prefix + "/src/main.ts::main", To: "import:@/deep/util", Kind: basetypes.EdgeImports, SourceFile: prefix + "/src/main.ts", Line: 3}

	g.AddNode(fileMain)
	g.AddNode(fileHelper)
	g.AddNode(fnMain)
	g.AddEdge(edge1)
	g.AddEdge(edge2)

	// Phase 2: TS 别名解析
	tsaliaslink.Resolve(tsaliaslink.Input{
		Graph:      idx.graph,
		Cache:      idx.prectx.TSAliasCache,
		RepoPrefix: idx.prectx.Repo.RepoPrefix,
		RootPath:   idx.prectx.Repo.RootPath,
		Logger:     idx.logger,
	})

	// 验证 edge1 (@/lib/helper) 被解析到 src/lib/helper.ts 文件节点
	resolved := false
	for _, e := range g.GetOutEdges(prefix + "/src/main.ts::main") {
		target := g.GetNode(e.To)
		if target != nil && target.FilePath == prefix+"/src/lib/helper.ts" {
			resolved = true
			assert.Equal(t, 0.9, e.Confidence, "alias resolution confidence should be 0.9")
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
