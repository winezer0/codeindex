package indexer_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

// BenchmarkMultiIndexer measures the shared-graph parse and global resolver path for two Go repositories.
func BenchmarkMultiIndexer(b *testing.B) {
	root := b.TempDir()
	backendRoot := writeBenchmarkRepo(b, root, "backend", map[string]string{
		"go.mod":         "module example.com/backend\ngo 1.21\n",
		"api/service.go": "package api\n\nfunc Process(value string) string { return value }\n",
	})
	frontendRoot := writeBenchmarkRepo(b, root, "frontend", map[string]string{
		"go.mod":    "module example.com/frontend\ngo 1.21\n",
		"main.go":   "package main\n\nimport \"example.com/backend/api\"\n\nfunc Run() string { return api.Process(\"ok\") }\n",
		"helper.go": "package main\n\nfunc Helper() {}\n",
	})
	config := indexer.DefaultConfig()
	config.EnableLSP = false
	config.EnableSCIP = false
	config.DisableSemanticEnrichment = true
	backend := precontext.Scan(precontext.ScanInput{RootPath: backendRoot, RepoPrefix: "backend", WorkspaceID: "bench"})
	frontend := precontext.Scan(precontext.ScanInput{RootPath: frontendRoot, RepoPrefix: "frontend", WorkspaceID: "bench"})
	registry := tsmgr.NewRegistry()
	registry.RegisterAll()
	repos := []indexer.RepoConfig{
		{Precontext: backend, Config: config},
		{Precontext: frontend, Config: config},
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		graph := graph_memory.New()
		multi := indexer.NewMultiIndexer(graph, registry, zap.NewNop())
		multi.RegisterWorkspace("bench", []string{"backend", "frontend"})
		if _, err := multi.IndexAll(b.Context(), repos); err != nil {
			b.Fatal(err)
		}
	}
}

func writeBenchmarkRepo(b *testing.B, root, name string, files map[string]string) string {
	b.Helper()
	repoRoot := filepath.Join(root, name)
	for relPath, content := range files {
		path := filepath.Join(repoRoot, filepath.FromSlash(relPath))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	return repoRoot
}
