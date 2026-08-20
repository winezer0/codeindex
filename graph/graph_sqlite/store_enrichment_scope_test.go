package graph_sqlite_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graphsidecar"
)

func TestEnrichmentRowsUseScopeAndNodeKey(t *testing.T) {
	s, err := graph_sqlite.Open(":memory:")
	require.NoError(t, err)
	defer s.Close()

	scopeA := registerSQLiteTestScope(t, s, "a")
	scopeB := registerSQLiteTestScope(t, s, "b")
	require.NoError(t, s.BulkSetChurn(scopeA.ScopeID, []graphsidecar.Churn{{NodeID: "shared", RepoPrefix: "wrong", CommitCount: 1}}))
	require.NoError(t, s.BulkSetChurn(scopeB.ScopeID, []graphsidecar.Churn{{NodeID: "shared", RepoPrefix: "wrong", CommitCount: 2}}))
	require.NoError(t, s.BulkSetCoverage(scopeA.ScopeID, []graphsidecar.Coverage{{NodeID: "shared", RepoPrefix: "wrong", Hit: 1}}))
	require.NoError(t, s.BulkSetCoverage(scopeB.ScopeID, []graphsidecar.Coverage{{NodeID: "shared", RepoPrefix: "wrong", Hit: 2}}))
	require.NoError(t, s.BulkSetReleases(scopeA.ScopeID, []graphsidecar.Release{{NodeID: "shared", RepoPrefix: "wrong", AddedIn: "v1"}}))
	require.NoError(t, s.BulkSetReleases(scopeB.ScopeID, []graphsidecar.Release{{NodeID: "shared", RepoPrefix: "wrong", AddedIn: "v2"}}))
	require.NoError(t, s.BulkSetBlame(scopeA.ScopeID, []graphsidecar.Blame{{NodeID: "shared", RepoPrefix: "wrong", Commit: "a"}}))
	require.NoError(t, s.BulkSetBlame(scopeB.ScopeID, []graphsidecar.Blame{{NodeID: "shared", RepoPrefix: "wrong", Commit: "b"}}))

	require.Len(t, s.ChurnRows(scopeA.ScopeID), 1)
	require.Len(t, s.ChurnRows(scopeB.ScopeID), 1)
	require.Len(t, s.CoverageRows(scopeA.ScopeID), 1)
	require.Len(t, s.CoverageRows(scopeB.ScopeID), 1)
	require.Len(t, s.ReleaseRows(scopeA.ScopeID), 1)
	require.Len(t, s.ReleaseRows(scopeB.ScopeID), 1)
	require.Len(t, s.BlameRows(scopeA.ScopeID), 1)
	require.Len(t, s.BlameRows(scopeB.ScopeID), 1)

	require.NoError(t, s.DeleteChurn(scopeA.ScopeID, []string{"shared"}))
	require.NoError(t, s.DeleteCoverage(scopeA.ScopeID, []string{"shared"}))
	require.NoError(t, s.DeleteReleases(scopeA.ScopeID, []string{"shared"}))
	require.NoError(t, s.DeleteBlame(scopeA.ScopeID, []string{"shared"}))
	require.Empty(t, s.ChurnRows(scopeA.ScopeID))
	require.Empty(t, s.CoverageRows(scopeA.ScopeID))
	require.Empty(t, s.ReleaseRows(scopeA.ScopeID))
	require.Empty(t, s.BlameRows(scopeA.ScopeID))
	require.Len(t, s.ChurnRows(scopeB.ScopeID), 1)
	require.Len(t, s.CoverageRows(scopeB.ScopeID), 1)
	require.Len(t, s.ReleaseRows(scopeB.ScopeID), 1)
	require.Len(t, s.BlameRows(scopeB.ScopeID), 1)
}

func TestEnrichmentWritesRejectUnknownScope(t *testing.T) {
	s, err := graph_sqlite.Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	require.ErrorContains(t, s.BulkSetChurn("missing", []graphsidecar.Churn{{NodeID: "n"}}), "not registered")
	require.ErrorContains(t, s.BulkSetCoverage("missing", []graphsidecar.Coverage{{NodeID: "n"}}), "not registered")
	require.ErrorContains(t, s.BulkSetReleases("missing", []graphsidecar.Release{{NodeID: "n"}}), "not registered")
	require.ErrorContains(t, s.BulkSetBlame("missing", []graphsidecar.Blame{{NodeID: "n"}}), "not registered")
}
