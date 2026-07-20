package indexer

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

func TestIndexCtxIndexesNestedReposWithoutParentDuplication(t *testing.T) {
	root := t.TempDir()
	writeNestedRepoFile(t, root, "go.mod", "module example.com/parent\n")
	writeNestedRepoFile(t, root, "main.go", "package main\nfunc Parent() {}\n")
	writeNestedRepoFile(t, root, "service/.git/HEAD", "ref: refs/heads/main\n")
	writeNestedRepoFile(t, root, "service/go.mod", "module example.com/service\n")
	writeNestedRepoFile(t, root, "service/main.go", "package main\nfunc Service() {}\n")

	graph := graph_memory.New()
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()
	cfg := DefaultConfig()
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.DisableSemanticEnrichment = true
	cfg.CrashIsolation = false

	idx, err := New(graph, reg, cfg, zap.NewNop())
	require.NoError(t, err)
	defer idx.Close()

	result, err := idx.IndexCtx(context.Background(), root)
	require.NoError(t, err)
	require.GreaterOrEqual(t, result.FileCount, 2)

	repoFiles := map[string][]string{}
	for _, node := range graph.AllNodes() {
		if node == nil || node.Kind != "file" {
			continue
		}
		repoFiles[node.RepoPrefix] = append(repoFiles[node.RepoPrefix], node.FilePath)
	}

	require.Contains(t, repoFiles, "example.com/parent")
	require.Contains(t, repoFiles, "example.com/service")
	for _, filePath := range repoFiles["example.com/parent"] {
		require.False(t, strings.Contains(filePath, "service/"), filePath)
	}
}

func writeNestedRepoFile(t *testing.T, root, relPath, content string) {
	t.Helper()
	fullPath := filepath.Join(root, filepath.FromSlash(relPath))
	require.NoError(t, os.MkdirAll(filepath.Dir(fullPath), 0o755))
	require.NoError(t, os.WriteFile(fullPath, []byte(content), 0o644))
}
