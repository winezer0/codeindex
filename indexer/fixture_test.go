package indexer_test

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/precontext/packageindex"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

// RepoFixture 构建测试用临时仓库。
type RepoFixture struct {
	files    map[string]string
	goMod    string
	tsConfig string
}

// NewRepoFixture 创建空夹具。
func NewRepoFixture() *RepoFixture {
	return &RepoFixture{
		files: make(map[string]string),
	}
}

// AddFile 添加文件到夹具。
func (f *RepoFixture) AddFile(relPath, content string) *RepoFixture {
	f.files[relPath] = content
	return f
}

// AddGoFiles 批量添加 Go 文件。
func (f *RepoFixture) AddGoFiles(files map[string]string) *RepoFixture {
	for path, content := range files {
		f.files[path] = content
	}
	return f
}

// SetGoMod 设置 go.mod 内容。
func (f *RepoFixture) SetGoMod(modulePath string) *RepoFixture {
	f.goMod = "module " + modulePath + "\ngo 1.21\n"
	return f
}

// SetTSConfig 设置 tsconfig.json 内容。
func (f *RepoFixture) SetTSConfig(content string) *RepoFixture {
	f.tsConfig = content
	return f
}

// Write 将夹具写入临时目录并返回根路径。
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

// NewIndexerForTest 创建测试用 Indexer 实例。
func NewIndexerForTest(t *testing.T, cfg indexer.IndexConfig) (*indexer.Indexer, *graph_memory.Graph) {
	t.Helper()
	cfg.DisableSemanticEnrichment = true
	g := graph_memory.New()
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()
	logger := zap.NewNop()

	idx, err := indexer.New(g, reg, cfg, logger)
	if err != nil {
		t.Fatalf("failed to create indexer: %v", err)
	}
	return idx, g
}

// IndexFixture 执行完整的 IndexCtx 管线并返回结果。
func IndexFixture(t *testing.T, fixture *RepoFixture, cfg indexer.IndexConfig) (*graph_memory.Graph, *indexer.Indexer, *indexer.IndexResult) {
	t.Helper()
	dir := fixture.Write(t)
	idx, g := NewIndexerForTest(t, cfg)

	res, err := idx.IndexCtx(t.Context(), dir)
	if err != nil {
		t.Fatalf("IndexCtx failed: %v", err)
	}
	return g, idx, res
}

// DefaultConfig 返回开箱即用的测试配置（关闭外部依赖）。
func DefaultConfig() indexer.IndexConfig {
	cfg := indexer.DefaultConfig()
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.DisableSemanticEnrichment = true
	cfg.CrashIsolation = false
	return cfg
}

// Ensure packageindex import is used.
var _ = packageindex.NewPackageIndex
