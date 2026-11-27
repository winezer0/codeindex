package indexer

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/codeindex/precontext/pkgindex"
	"github.com/winezer0/parser/tsmgr"
)

func newTestIndexer(t *testing.T) *Indexer {
	t.Helper()
	idx := newGraphTestIndexer(t)
	require.NoError(t, idx.registry.RegisterAll())
	return idx
}

// newGraphTestIndexer creates an isolated indexer for tests that supply graph facts directly.
func newGraphTestIndexer(t *testing.T) *Indexer {
	t.Helper()
	cfg := DefaultConfig()
	cfg.EnableSemanticPhase = false
	g := graph_memory.New()
	reg := tsmgr.NewRegistry()
	idx, err := New(g, reg, cfg, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, idx.Close()) })
	return idx
}

// TestPhase0PreScan_GoMod verifies that go.mod scanning only caches the module context.
func TestPhase0PreScan_GoMod(t *testing.T) {
	idx := newTestIndexer(t)
	dir := t.TempDir()
	writeFileT(t, dir, "go.mod", "module example.com/test\ngo 1.21\nrequire github.com/gin-gonic/gin v1.9.0\n")
	idx.Phase0PreScan(dir)
	require.NotNil(t, idx.prectx)
	require.Len(t, idx.prectx.Manifests, 1)
	assert.Equal(t, "github.com/gin-gonic/gin", idx.prectx.Manifests[0].Path)
	assert.Empty(t, graph_testutil.AllNodes(t, context.Background(), idx.graph), "phase0 should not write graph nodes")
	assert.Empty(t, graph_testutil.AllEdges(t, context.Background(), idx.graph), "phase0 should not write graph edges")
}

// TestPhase0PreScan_NoManifests verifies no panic when there are no manifest files.
func TestPhase0PreScan_NoManifests(t *testing.T) {
	idx := newTestIndexer(t)
	dir := t.TempDir()
	require.NotPanics(t, func() {
		idx.Phase0PreScan(dir)
	})
}

// TestPhase0PreScan_PackageIndex verifies package name index construction.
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

// TestPhase0PreScan_AliasPreload verifies TS alias preloading.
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
	assert.Equal(t, "services/order", project.ID)
	assert.Equal(t, filepath.Join(dir, "services", "order"), project.Root)
}

// TestPhase0PreScan_NilGuard verifies nil graph does not panic.
func TestPhase0PreScan_NilGuard(t *testing.T) {
	idx := &Indexer{}
	require.NotPanics(t, func() {
		idx.Phase0PreScan("/nonexistent")
	})
}

// TestScanManifests_GoMod verifies go.mod parsing.
func TestScanManifests_GoMod(t *testing.T) {
	dir := t.TempDir()
	writeFileT(t, dir, "go.mod", "module example.com/test\ngo 1.21\nrequire github.com/gin-gonic/gin v1.9.0\n")
	specs := manifest.ScanRoot(dir)
	assert.Greater(t, len(specs), 0, "should parse go.mod deps")
}

// writeFileT writes a test file
func writeFileT(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0644))
}

// Ensure packageindex package is referenced
var _ = pkgindex.NewPackageIndex
