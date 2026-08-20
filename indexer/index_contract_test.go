package indexer

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

func TestContextContractStale(t *testing.T) {
	if !ContextContractStale("") {
		t.Fatal("empty metadata must require a rebuild")
	}
	if !ContextContractStale(`{"__codeindex_context_contract":1}`) {
		t.Fatal("old context contract must require a rebuild")
	}
	if !ContextContractStale(`{"__codeindex_context_contract":2}`) {
		t.Fatal("context contract without extractor versions must require a rebuild")
	}
}

func TestContextContractSnapshot(t *testing.T) {
	if ContextContractStale(contextContractSnapshot()) {
		t.Fatal("generated context contract must be current")
	}
}

func TestContextContractSnapshotIncludesExtractorVersions(t *testing.T) {
	if got := contextContractSnapshot(); !strings.Contains(got, `"extractors"`) {
		t.Fatalf("snapshot missing extractor versions: %s", got)
	}
}

func TestIndexCtxRebuildsStaleContextContract(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/app\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nfunc Main() {}\n"), 0o644))

	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "index.sqlite"))
	require.NoError(t, err)
	defer store.Close()
	scopeID, err := scope.BuildScopeID("workspace", "repository", ".")
	require.NoError(t, err)
	require.NoError(t, store.SetRepoIndexStateContext(context.Background(), graph_store.RepoIndexState{
		ScopeID:           scopeID,
		WorkspaceID:       "workspace",
		RepositoryID:      "repository",
		RepoPrefix:        "repo",
		ProjectID:         ".",
		ExtractorVersions: `{"__codeindex_context_contract":1}`,
	}))
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "old", FilePath: "old.go", RepoPrefix: "repo", WorkspaceID: "workspace", RepositoryID: "repository", ProjectID: ".", ScopeID: scopeID})

	registry := tsmgr.NewRegistry()
	registry.RegisterAll()
	idx, err := New(store, registry, IndexConfig{RepoPrefix: "repo", WorkspaceID: "workspace", RepositoryID: "repository", DisableSemanticEnrichment: true}, zap.NewNop())
	require.NoError(t, err)
	defer idx.Close()
	result, err := idx.IndexCtx(t.Context(), root)
	require.NoError(t, err)
	require.True(t, result.ContextContractRebuilt)
	require.Nil(t, graph_testutil.Node(t, context.Background(), store, "old"))
	state, found, err := store.GetRepoIndexStateContext(context.Background(), scopeID)
	require.NoError(t, err)
	require.True(t, found)
	require.False(t, ContextContractStale(state.ExtractorVersions))
}
