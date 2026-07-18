package indexer3

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/modules"
	"github.com/winezer0/codeindex/resolver3/tsaliasutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

func newTestIndexer(t *testing.T) *Indexer3 {
	t.Helper()
	cfg := DefaultConfig()
	cfg.DisableSemanticEnrichment = true
	g := graph_memory.New()
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()
	idx, err := New(g, reg, cfg, zap.NewNop())
	require.NoError(t, err)
	return idx
}

// TestPhase0PreScan_GoMod 验证 go.mod 扫描产出依赖节点。
func TestPhase0PreScan_GoMod(t *testing.T) {
	idx := newTestIndexer(t)
	dir := t.TempDir()
	writeFileT(t, dir, "go.mod", "module example.com/test\ngo 1.21\nrequire github.com/gin-gonic/gin v1.9.0\n")

	idx.Phase0PreScan(dir)

	allNodes := idx.graph.AllNodes()
	foundDep := false
	for _, n := range allNodes {
		// BuildGraphArtifacts uses shortName, so the node name is "gin"
		if n.Name == "gin" || n.Name == "github.com/gin-gonic/gin" {
			foundDep = true
			break
		}
	}
	assert.True(t, foundDep, "should create dependency node from go.mod")
}

// TestPhase0PreScan_NoManifests 验证无清单文件时不 panic。
func TestPhase0PreScan_NoManifests(t *testing.T) {
	idx := newTestIndexer(t)
	dir := t.TempDir()

	require.NotPanics(t, func() {
		idx.Phase0PreScan(dir)
	})
}

// TestPhase0PreScan_PackageIndex 验证包名索引构建。
func TestPhase0PreScan_PackageIndex(t *testing.T) {
	idx := newTestIndexer(t)
	dir := t.TempDir()
	writeFileT(t, dir, "go.mod", "module example.com/test\ngo 1.21\n")
	writeFileT(t, dir, "internal/auth/handler.go", "package auth\nfunc Handler(){}\n")

	idx.Phase0PreScan(dir)

	pkgIdx := idx.PackageIndex()
	require.NotNil(t, pkgIdx)

	dirs, ok := pkgIdx.Resolve(".", "example.com/test/internal/auth")
	assert.True(t, ok, "should resolve auth package")
	assert.Equal(t, "internal/auth", dirs)
}

// TestPhase0PreScan_AliasPreload 验证 TS 别名预加载。
func TestPhase0PreScan_AliasPreload(t *testing.T) {
	idx := newTestIndexer(t)
	idx.tsalias = tsaliasutil.New()
	dir := t.TempDir()

	writeFileT(t, dir, "tsconfig.json", `{
		"compilerOptions": {
			"baseUrl": "./src",
			"paths": {"@/*": ["lib/*"]}
		}
	}`)

	idx.repoPrefix = "frontend"
	idx.rootPath = dir
	idx.Phase0PreScan(dir)

	coll := idx.tsalias.LoadCollection("frontend", dir)
	assert.NotNil(t, coll, "alias collection should be loaded")
}

// TestPhase0PreScan_NilGuard 验证 nil graph 不 panic。
func TestPhase0PreScan_NilGuard(t *testing.T) {
	idx := &Indexer3{}
	require.NotPanics(t, func() {
		idx.Phase0PreScan("/nonexistent")
	})
}

// TestScanManifests_GoMod 验证 go.mod 解析。
func TestScanManifests_GoMod(t *testing.T) {
	dir := t.TempDir()
	writeFileT(t, dir, "go.mod", "module example.com/test\ngo 1.21\nrequire github.com/gin-gonic/gin v1.9.0\n")

	specs := scanManifests(dir)
	assert.Greater(t, len(specs), 0, "should parse go.mod deps")
}

// TestCollectImportNodes 验证 import 节点收集。
func TestCollectImportNodes(t *testing.T) {
	idx := newTestIndexer(t)
	idx.repoPrefix = "test"

	// byRepo 索引只包含非空 RepoPrefix 的节点
	idx.graph.AddNode(&basetypes.Node{ID: "imp1", Kind: basetypes.KindImport, Name: "fmt", RepoPrefix: "test"})
	idx.graph.AddNode(&basetypes.Node{ID: "fn1", Kind: basetypes.KindFunction, Name: "main", RepoPrefix: "test"})

	imports := idx.collectImportNodes()
	assert.Len(t, imports, 1, "should collect only import nodes")
	if len(imports) > 0 {
		assert.Equal(t, "imp1", imports[0].ID)
	}
}

// writeFileT 写入测试文件
func writeFileT(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0644))
}

// Ensure modules package is referenced
var _ = modules.NewPackageIndex
