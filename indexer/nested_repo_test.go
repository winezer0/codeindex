package indexer

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

func TestIndexCtxIndexesNestedReposWithoutParentDuplication(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping nested-repository integration fixture in short mode")
	}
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
	for _, node := range graph_testutil.AllNodes(t, context.Background(), graph) {
		if node == nil || node.Kind != "file" {
			continue
		}
		repoFiles[node.RepoPrefix] = append(repoFiles[node.RepoPrefix], node.FilePath)
	}

	require.Contains(t, repoFiles, "example.com/parent|.")
	require.Contains(t, repoFiles, "example.com/service|service")
	for _, filePath := range repoFiles["example.com/parent|."] {
		require.False(t, strings.Contains(filePath, "service/"), filePath)
	}
}

func TestIndexCtxTreatsLocalGoReplaceAsProjectOnly(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping nested-repository integration fixture in short mode")
	}
	root := t.TempDir()
	writeNestedRepoFile(t, root, "go.mod", `module example.com/parent

require example.com/lib v0.0.0
replace example.com/lib => ./third_party/lib
`)
	writeNestedRepoFile(t, root, "main.go", "package main\nfunc Parent() {}\n")
	writeNestedRepoFile(t, root, "third_party/lib/go.mod", "module example.com/lib\n")
	writeNestedRepoFile(t, root, "third_party/lib/lib.go", "package lib\nfunc LocalLib() {}\n")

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

	_, err = idx.IndexCtx(context.Background(), root)
	require.NoError(t, err)

	var localFile *basetypes.Node
	for _, node := range graph_testutil.AllNodes(t, context.Background(), graph) {
		if node != nil && node.Kind == basetypes.KindFile && filepath.ToSlash(node.FilePath) == "third_party/lib/lib.go" {
			localFile = node
			break
		}
	}
	require.NotNil(t, localFile)
	require.Equal(t, "example.com/parent|.", localFile.RepoPrefix)
	require.Equal(t, "third_party/lib", localFile.ProjectID)
	require.Empty(t, graph_testutil.NodesByRepoPrefix(t, context.Background(), graph, "example.com/lib"))
}

func writeNestedRepoFile(t *testing.T, root, relPath, content string) {
	t.Helper()
	fullPath := filepath.Join(root, filepath.FromSlash(relPath))
	require.NoError(t, os.MkdirAll(filepath.Dir(fullPath), 0o755))
	require.NoError(t, os.WriteFile(fullPath, []byte(content), 0o644))
}
