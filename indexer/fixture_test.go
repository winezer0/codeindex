package indexer_test

import (
	"log/slog"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/precontext/pkgindex"
	"github.com/winezer0/parser/tsmgr"
)

// RepoFixture builds a temporary repository for testing.
type RepoFixture struct {
	files    map[string]string
	goMod    string
	tsConfig string
}

// NewRepoFixture creates an empty fixture.
func NewRepoFixture() *RepoFixture {
	return &RepoFixture{
		files: make(map[string]string),
	}
}

// AddFile adds a file to the fixture.
func (f *RepoFixture) AddFile(relPath, content string) *RepoFixture {
	f.files[relPath] = content
	return f
}

// AddGoFiles adds Go files in batch.
func (f *RepoFixture) AddGoFiles(files map[string]string) *RepoFixture {
	for path, content := range files {
		f.files[path] = content
	}
	return f
}

// SetGoMod sets the go.mod content.
func (f *RepoFixture) SetGoMod(modulePath string) *RepoFixture {
	f.goMod = "module " + modulePath + "\ngo 1.21\n"
	return f
}

// SetTSConfig sets the tsconfig.json content.
func (f *RepoFixture) SetTSConfig(content string) *RepoFixture {
	f.tsConfig = content
	return f
}

// Write writes the fixture to a temporary directory and returns the root path.
func (f *RepoFixture) Write(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if f.goMod != "" {
		writeFile(t, dir, "go.mod", f.goMod)
	}
	if f.tsConfig != "" {
		writeFile(t, dir, "tsconfig.json", f.tsConfig)
	}
	for relPath, content := range f.files {
		writeFile(t, dir, relPath, content)
	}
	return dir
}

// NewIndexerForTest creates an Indexer instance for testing.
func NewIndexerForTest(t *testing.T, cfg indexer.IndexConfig) (*indexer.Indexer, *graph_memory.Graph) {
	t.Helper()
	cfg.EnableSemanticPhase = false
	g := graph_memory.New()
	reg := tsmgr.NewRegistry()
	reg.RegisterAllWithOptions(cfg.ParserOptions)
	var logger *slog.Logger
	idx, err := indexer.New(g, reg, cfg, logger)
	if err != nil {
		t.Fatalf("failed to create indexer: %v", err)
	}
	return idx, g
}

// IndexFixture executes the complete IndexCtx pipeline and returns the result.
func IndexFixture(t *testing.T, fixture *RepoFixture, cfg indexer.IndexConfig) (*graph_memory.Graph, *indexer.Indexer, *indexer.IndexResult) {
	t.Helper()
	dir := fixture.Write(t)
	idx, g := NewIndexerForTest(t, cfg)
	t.Cleanup(func() {
		_ = idx.Close()
	})
	res, err := idx.IndexCtx(t.Context(), dir)
	if err != nil {
		t.Fatalf("IndexCtx failed: %v", err)
	}
	return g, idx, res
}

// IndexSemanticFixture executes the complete pipeline with built-in semantic providers enabled.
func IndexSemanticFixture(t *testing.T, fixture *RepoFixture) (*graph_memory.Graph, *indexer.Indexer, *indexer.IndexResult) {
	t.Helper()
	dir := fixture.Write(t)
	cfg := indexer.DefaultConfig()
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.CrashIsolation = false
	graph := graph_memory.New()
	registry := tsmgr.NewRegistry()
	registry.RegisterAll()
	idx, err := indexer.New(graph, registry, cfg, nil)
	if err != nil {
		t.Fatalf("create semantic indexer: %v", err)
	}
	t.Cleanup(func() { _ = idx.Close() })
	result, err := idx.IndexCtx(t.Context(), dir)
	if err != nil {
		t.Fatalf("semantic IndexCtx failed: %v", err)
	}
	return graph, idx, result
}

// IndexVulnDemoFixture indexes a repository fixture stored under vulndemo/others.
func IndexVulnDemoFixture(t *testing.T, relativePath string, cfg indexer.IndexConfig) (*graph_memory.Graph, *indexer.Indexer, *indexer.IndexResult) {
	t.Helper()
	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("failed to locate indexer fixture helper")
	}
	root := filepath.Join(filepath.Dir(currentFile), "..", "..", "vulndemo", "others", relativePath)
	idx, graph := NewIndexerForTest(t, cfg)
	t.Cleanup(func() { _ = idx.Close() })
	result, err := idx.IndexCtx(t.Context(), root)
	if err != nil {
		t.Fatalf("IndexCtx failed: %v", err)
	}
	return graph, idx, result
}

// DefaultConfig returns a ready-to-use test configuration (with external dependencies disabled).
func DefaultConfig() indexer.IndexConfig {
	cfg := indexer.DefaultConfig()
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.EnableSemanticPhase = false
	cfg.CrashIsolation = false
	return cfg
}

// Ensure packageindex import is used.
var _ = pkgindex.NewPackageIndex
