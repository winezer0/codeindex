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

// TestRepoIndexStateScopeLifecycle preserves registration across writes and invalidation.
func TestRepoIndexStateScopeLifecycle(t *testing.T) {
	ctx := context.Background()
	s := openIndexStateStore(t)
	codeScope := scope.CodeScope{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."}
	var err error
	codeScope.ScopeID, err = scope.BuildScopeID(codeScope.WorkspaceID, codeScope.RepoPrefix, codeScope.ProjectID)
	require.NoError(t, err)
	require.NoError(t, s.RegisterScopeContext(ctx, codeScope))
	_, found, err := s.GetRepoIndexStateContext(ctx, codeScope.ScopeID)
	require.NoError(t, err)
	require.False(t, found)
	// Zero timestamps and empty snapshots remain valid explicitly written state.
	want := graph_store.RepoIndexState{ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID}
	for i := 0; i < 2; i++ {
		require.NoError(t, s.SetRepoIndexStateContext(ctx, want))
		require.NoError(t, s.RegisterScopeContext(ctx, codeScope))
		got, found, err := s.GetRepoIndexStateContext(ctx, codeScope.ScopeID)
		require.NoError(t, err)
		require.True(t, found)
		require.Equal(t, want, got)
		require.NoError(t, s.InvalidateRepoIndexStateContext(ctx, codeScope.ScopeID))
		_, found, err = s.GetRepoIndexStateContext(ctx, codeScope.ScopeID)
		require.NoError(t, err)
		require.False(t, found)
		gotScope, found, err := s.GetScopeContext(ctx, codeScope.ScopeID)
		require.NoError(t, err)
		require.True(t, found)
		require.Equal(t, codeScope.ScopeID, gotScope.ScopeID)
	}
}

// TestRepoIndexStateReopen preserves state presence across persistence and invalidation.
func TestRepoIndexStateReopen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "state.sqlite")
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	require.NoError(t, err)
	want := graph_store.RepoIndexState{ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", IndexedSHA: "revision"}
	for stage := 0; stage < 3; stage++ {
		s, err := graph_sqlite.Open(path)
		require.NoError(t, err)
		if stage == 0 {
			require.NoError(t, s.SetRepoIndexStateContext(ctx, want))
		} else {
			got, found, err := s.GetRepoIndexStateContext(ctx, scopeID)
			require.NoError(t, err)
			require.Equal(t, stage == 1, found)
			if found {
				require.Equal(t, want, got)
			}
			_, registered, err := s.GetScopeContext(ctx, scopeID)
			require.NoError(t, err)
			require.True(t, registered)
			require.NoError(t, s.InvalidateRepoIndexStateContext(ctx, scopeID))
		}
		require.NoError(t, s.Close())
	}
}
