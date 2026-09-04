package graph_sqlite_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
)

func openIndexStateStore(t *testing.T) *graph_sqlite.Store {
	t.Helper()
	s, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "is.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	return s
}
func TestRepoIndexState_RoundTrip(t *testing.T) {
	s := openIndexStateStore(t)
	scopeID, err := scope.BuildScopeID("workspace", "gortex", ".")
	require.NoError(t, err)
	// Absent state reads back as (zero, false, nil).
	got, ok, err := s.GetRepoIndexStateContext(context.Background(), scopeID)
	require.NoError(t, err)
	require.False(t, ok)
	require.Equal(t, scopeID, got.ScopeID)
	want := graph_store.RepoIndexState{
		ScopeID:                  scopeID,
		WorkspaceID:              "workspace",
		RepoPrefix:               "gortex",
		ProjectID:                ".",
		IndexedSHA:               "abc123",
		Dirty:                    true,
		IndexedAt:                1700000000,
		WorkspaceFP:              "deadbeef",
		NodeCount:                42,
		EdgeCount:                99,
		AnalysisContractSnapshot: `{"go":2}`,
	}
	require.NoError(t, s.SetRepoIndexStateContext(context.Background(), want))
	got, ok, err = s.GetRepoIndexStateContext(context.Background(), scopeID)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, want, got)
	// Upsert replaces in place (one row per scope).
	want.IndexedSHA = "def456"
	want.Dirty = false
	require.NoError(t, s.SetRepoIndexStateContext(context.Background(), want))
	got, ok, err = s.GetRepoIndexStateContext(context.Background(), scopeID)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "def456", got.IndexedSHA)
	require.False(t, got.Dirty)
	// A different repo is isolated.
	_, ok, err = s.GetRepoIndexStateContext(context.Background(), "other-scope")
	require.NoError(t, err)
	require.False(t, ok)
	var invalidator graph_store.RepoIndexStateInvalidator = s
	require.NoError(t, invalidator.InvalidateRepoIndexStateContext(context.Background(), scopeID))
	_, ok, err = s.GetRepoIndexStateContext(context.Background(), scopeID)
	require.NoError(t, err)
	require.False(t, ok)
}
