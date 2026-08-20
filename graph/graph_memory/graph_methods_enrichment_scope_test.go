package graph_memory

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graphsidecar"
)

func TestEnrichmentRowsUseScopeAndNodeKey(t *testing.T) {
	g := New()
	scopeA := registerMemoryTestScope(t, g, "a")
	scopeB := registerMemoryTestScope(t, g, "b")
	require.NoError(t, g.BulkSetChurn(scopeA, []graphsidecar.Churn{{NodeID: "shared", RepoPrefix: "a", CommitCount: 1}}))
	require.NoError(t, g.BulkSetChurn(scopeB, []graphsidecar.Churn{{NodeID: "shared", RepoPrefix: "b", CommitCount: 2}}))
	require.NoError(t, g.BulkSetCoverage(scopeA, []graphsidecar.Coverage{{NodeID: "shared", RepoPrefix: "a", Hit: 1}}))
	require.NoError(t, g.BulkSetCoverage(scopeB, []graphsidecar.Coverage{{NodeID: "shared", RepoPrefix: "b", Hit: 2}}))
	require.NoError(t, g.BulkSetReleases(scopeA, []graphsidecar.Release{{NodeID: "shared", RepoPrefix: "a", AddedIn: "v1"}}))
	require.NoError(t, g.BulkSetReleases(scopeB, []graphsidecar.Release{{NodeID: "shared", RepoPrefix: "b", AddedIn: "v2"}}))
	require.NoError(t, g.BulkSetBlame(scopeA, []graphsidecar.Blame{{NodeID: "shared", RepoPrefix: "a", Commit: "a"}}))
	require.NoError(t, g.BulkSetBlame(scopeB, []graphsidecar.Blame{{NodeID: "shared", RepoPrefix: "b", Commit: "b"}}))

	require.Len(t, g.ChurnRows(scopeA), 1)
	require.Len(t, g.ChurnRows(scopeB), 1)
	require.Len(t, g.CoverageRows(scopeA), 1)
	require.Len(t, g.CoverageRows(scopeB), 1)
	require.Len(t, g.ReleaseRows(scopeA), 1)
	require.Len(t, g.ReleaseRows(scopeB), 1)
	require.Len(t, g.BlameRows(scopeA), 1)
	require.Len(t, g.BlameRows(scopeB), 1)

	require.NoError(t, g.DeleteChurn(scopeA, []string{"shared"}))
	require.NoError(t, g.DeleteCoverage(scopeA, []string{"shared"}))
	require.NoError(t, g.DeleteReleases(scopeA, []string{"shared"}))
	require.NoError(t, g.DeleteBlame(scopeA, []string{"shared"}))
	require.Empty(t, g.ChurnRows(scopeA))
	require.Empty(t, g.CoverageRows(scopeA))
	require.Empty(t, g.ReleaseRows(scopeA))
	require.Empty(t, g.BlameRows(scopeA))
	require.Len(t, g.ChurnRows(scopeB), 1)
	require.Len(t, g.CoverageRows(scopeB), 1)
	require.Len(t, g.ReleaseRows(scopeB), 1)
	require.Len(t, g.BlameRows(scopeB), 1)
}

func TestEnrichmentWritesRejectUnknownScope(t *testing.T) {
	g := New()
	require.ErrorContains(t, g.BulkSetChurn("missing", []graphsidecar.Churn{{NodeID: "n"}}), "not registered")
	require.ErrorContains(t, g.BulkSetCoverage("missing", []graphsidecar.Coverage{{NodeID: "n"}}), "not registered")
	require.ErrorContains(t, g.BulkSetReleases("missing", []graphsidecar.Release{{NodeID: "n"}}), "not registered")
	require.ErrorContains(t, g.BulkSetBlame("missing", []graphsidecar.Blame{{NodeID: "n"}}), "not registered")
}
