package indexer

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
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
	if ContextContractStale(contextContractSnapshot(true)) {
		t.Fatal("generated context contract must be current")
	}
}
func TestContextContractSnapshotIncludesAnalysisContract(t *testing.T) {
	if got := contextContractSnapshot(true); !strings.Contains(got, `"extractors"`) {
		t.Fatalf("snapshot missing extractor versions: %s", got)
	}
	for _, key := range []string{`"import_semantics"`, `"resolver_rules"`, `"standard_library"`, `"external_api_catalog"`} {
		if !strings.Contains(contextContractSnapshot(true), key) {
			t.Fatalf("snapshot missing cache identity component %s", key)
		}
	}
}

func TestContextContractSnapshotTracksFullValueFlow(t *testing.T) {
	disabled := contextContractSnapshotWithCapabilities(false, false)
	enabled := contextContractSnapshotWithCapabilities(false, true)
	require.False(t, analysiscontract.RuntimeIndexContractStale(disabled, false, false))
	require.False(t, analysiscontract.RuntimeIndexContractStale(enabled, false, true))
	require.True(t, analysiscontract.RuntimeIndexContractStale(disabled, false, true))
	require.True(t, analysiscontract.RuntimeIndexContractStale(enabled, false, false))
	require.Contains(t, enabled, `"full_value_flow_status":"complete"`)
	require.Contains(t, disabled, `"full_value_flow_status":"disabled"`)
}
func TestIndexCtxRebuildsStaleContextContract(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/app\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nfunc Main() {}\n"), 0o644))
	databasePath := filepath.Join(t.TempDir(), "index.sqlite")
	store, err := graph_sqlite.Open(databasePath)
	require.NoError(t, err)
	defer store.Close()
	repoPrefix := "repo|."
	scopeID, err := scope.BuildScopeID("workspace", repoPrefix, ".")
	require.NoError(t, err)
	require.NoError(t, store.SetRepoIndexStateContext(context.Background(), graph_store.RepoIndexState{
		ScopeID:                  scopeID,
		WorkspaceID:              "workspace",
		RepoPrefix:               repoPrefix,
		ProjectID:                ".",
		AnalysisContractSnapshot: `{"__codeindex_context_contract":1}`,
	}))
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "old", FilePath: "old.go", RepoPrefix: repoPrefix, WorkspaceID: "workspace", ProjectID: ".", ScopeID: scopeID})
	registry := tsmgr.NewRegistry()
	registry.RegisterAll()
	idx, err := New(store, registry, IndexConfig{RepoPrefix: "repo", WorkspaceID: "workspace", EnableSemanticPhase: false}, nil)
	require.NoError(t, err)
	defer idx.Close()
	result, err := idx.IndexCtx(t.Context(), root)
	require.NoError(t, err)
	require.True(t, result.ContextContractRebuilt)
	require.Nil(t, graph_testutil.Node(t, context.Background(), store, "old"))
	state, found, err := store.GetRepoIndexStateContext(context.Background(), scopeID)
	require.NoError(t, err)
	require.True(t, found)
	require.False(t, ContextContractStale(state.AnalysisContractSnapshot))
	require.False(t, analysiscontract.RuntimeContractStale(state.AnalysisContractSnapshot, false))
	require.NoError(t, store.Close())
	reader, err := graph_sqlite.OpenReadOnly(databasePath)
	require.NoError(t, err)
	require.NoError(t, reader.Close())
	reopened, err := graph_sqlite.Open(databasePath)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, reopened.Close()) })
	secondIndexer, err := New(reopened, NewRegistry(), IndexConfig{RepoPrefix: "repo", WorkspaceID: "workspace", EnableSemanticPhase: false}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, secondIndexer.Close()) })
	second, err := secondIndexer.IndexCtx(t.Context(), root)
	require.NoError(t, err)
	require.False(t, second.ContextContractRebuilt)
}

func TestRuntimeContractDetectsCallableFallbackChange(t *testing.T) {
	snapshot := contextContractSnapshot(true)
	require.False(t, analysiscontract.RuntimeContractStale(snapshot, true))
	require.True(t, analysiscontract.RuntimeContractStale(snapshot, false))
}
