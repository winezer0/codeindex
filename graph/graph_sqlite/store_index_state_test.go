package graph_sqlite_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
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

	// Absent state reads back as (zero, false, nil).
	got, ok, err := s.GetRepoIndexStateContext(context.Background(), "gortex")
	require.NoError(t, err)
	require.False(t, ok)
	require.Equal(t, "gortex", got.RepoPrefix)

	want := graph_store.RepoIndexState{
		RepoPrefix:        "gortex",
		IndexedSHA:        "abc123",
		Dirty:             true,
		IndexedAt:         1700000000,
		WorkspaceFP:       "deadbeef",
		NodeCount:         42,
		EdgeCount:         99,
		ExtractorVersions: `{"go":2}`,
	}
	require.NoError(t, s.SetRepoIndexStateContext(context.Background(), want))

	got, ok, err = s.GetRepoIndexStateContext(context.Background(), "gortex")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, want, got)

	// Upsert replaces in place (one row per repo_prefix).
	want.IndexedSHA = "def456"
	want.Dirty = false
	require.NoError(t, s.SetRepoIndexStateContext(context.Background(), want))
	got, ok, err = s.GetRepoIndexStateContext(context.Background(), "gortex")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "def456", got.IndexedSHA)
	require.False(t, got.Dirty)

	// A different repo is isolated.
	_, ok, err = s.GetRepoIndexStateContext(context.Background(), "other")
	require.NoError(t, err)
	require.False(t, ok)
}
