package indexer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/codeindex/precontext/packageindex"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

func newTestIndexer(t *testing.T) *Indexer {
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

// TestPhase0PreScan_GoMod 验证 go.mod 扫描只缓存模块上下文。
func TestPhase0PreScan_GoMod(t *testing.T) {
	idx := newTestIndexer(t)
	dir := t.TempDir()
	writeFileT(t, dir, "go.mod", "module example.com/test\ngo 1.21\nrequire github.com/gin-gonic/gin v1.9.0\n")

	idx.Phase0PreScan(dir)

	require.NotNil(t, idx.prectx)
	require.Len(t, idx.prectx.Manifests, 1)
	assert.Equal(t, "github.com/gin-gonic/gin", idx.prectx.Manifests[0].Path)
	assert.Empty(t, idx.graph.AllNodes(), "phase0 should not write graph nodes")
	assert.Empty(t, idx.graph.AllEdges(), "phase0 should not write graph edges")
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

	require.NotNil(t, idx.prectx)
	coll := idx.prectx.TSAliasCache.LoadCollection("frontend", dir)
	assert.NotNil(t, coll, "alias collection should be loaded")
}

func TestPhase0PreScan_ProjectIndex(t *testing.T) {
	idx := newTestIndexer(t)
	dir := t.TempDir()
	writeFileT(t, dir, "go.mod", "module example.com/root\ngo 1.21\n")
	writeFileT(t, dir, "services/order/go.mod", "module example.com/order\ngo 1.21\n")
	writeFileT(t, dir, "services/order/main.go", "package order\n")

	idx.Phase0PreScan(dir)

	require.NotNil(t, idx.prectx)
	require.NotNil(t, idx.prectx.ProjectIndex)
	project, ok := idx.prectx.ProjectIndex.LookupRelPath("services/order/main.go")
	require.True(t, ok)
	assert.Equal(t, "order", project.ID)
	assert.Equal(t, filepath.Join(dir, "services", "order"), project.Root)
}

// TestPhase0PreScan_NilGuard 验证 nil graph 不 panic。
func TestPhase0PreScan_NilGuard(t *testing.T) {
	idx := &Indexer{}
	require.NotPanics(t, func() {
		idx.Phase0PreScan("/nonexistent")
	})
}

// TestScanManifests_GoMod 验证 go.mod 解析。
func TestScanManifests_GoMod(t *testing.T) {
	dir := t.TempDir()
	writeFileT(t, dir, "go.mod", "module example.com/test\ngo 1.21\nrequire github.com/gin-gonic/gin v1.9.0\n")

	specs := manifest.ScanRoot(dir)
	assert.Greater(t, len(specs), 0, "should parse go.mod deps")
}

// writeFileT 写入测试文件
func writeFileT(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0644))
}

// Ensure packageindex package is referenced
var _ = packageindex.NewPackageIndex
