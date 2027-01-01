package graph_sqlite

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// metadataCountScope constructs canonical inline scope facts for transactional count tests.
func metadataCountScope(t *testing.T, workspace, repo, project string) scope.CodeScope {
	t.Helper()
	codeScope := scope.CodeScope{WorkspaceID: workspace, RepoPrefix: repo, ProjectID: project}
	var err error
	codeScope.ScopeID, err = scope.BuildScopeID(workspace, repo, project)
	require.NoError(t, err)
	return codeScope
}

// metadataCountState supplies intentionally stale counters so publication must recompute them from its transaction.
func metadataCountState(codeScope scope.CodeScope) graph_store.RepoIndexState {
	return graph_store.RepoIndexState{WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID, NodeCount: 999, EdgeCount: 999, IndexedAt: 1}
}

// metadataCountAssert compares stored transaction counters with the previous authoritative queries.
func metadataCountAssert(t *testing.T, s *Store, state graph_store.RepoIndexState, wantNodes, wantEdges int) {
	t.Helper()
	var nodes, edges, legacyNodes, legacyEdges int
	require.NoError(t, s.shadowTx.QueryRow(`SELECT node_count,edge_count FROM code_scopes WHERE scope_id=?`, state.ScopeID).Scan(&nodes, &edges))
	require.Equal(t, wantNodes, nodes)
	require.Equal(t, wantEdges, edges)
	if state.RepoPrefix == "" {
		require.NoError(t, s.shadowTx.QueryRow(`SELECT COUNT(*) FROM nodes`).Scan(&legacyNodes))
		require.NoError(t, s.shadowTx.QueryRow(`SELECT COUNT(*) FROM edges`).Scan(&legacyEdges))
	} else {
		require.NoError(t, s.shadowTx.QueryRow(`SELECT COUNT(*) FROM nodes WHERE workspace_id=? AND repo_prefix=?`, state.WorkspaceID, state.RepoPrefix).Scan(&legacyNodes))
		require.NoError(t, s.shadowTx.QueryRow(`SELECT COUNT(*) FROM edges e JOIN nodes n ON n.id=e.from_id WHERE n.workspace_id=? AND n.repo_prefix=?`, state.WorkspaceID, state.RepoPrefix).Scan(&legacyEdges))
	}
	require.Equal(t, legacyNodes, nodes)
	require.Equal(t, legacyEdges, edges)
}

// TestShadowMetadataRepositoryCounts covers deduplication, zero-degree nodes, projects, workspaces and source-owned edges.
func TestShadowMetadataRepositoryCounts(t *testing.T) {
	for _, private := range []bool{false, true} {
		name := "ordinary"
		if private {
			name = "private_deferred_indexes"
		}
		t.Run(name, func(t *testing.T) {
			var s *Store
			if private {
				s, _ = h24PrivateStore(t)
			} else {
				var err error
				s, err = Open(":memory:")
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, s.Close()) })
			}
			a := metadataCountScope(t, "workspace-a", "repo", "project-a")
			a2 := metadataCountScope(t, "workspace-a", "repo", "project-b")
			otherWorkspace := metadataCountScope(t, "workspace-b", "repo", "project-a")
			otherRepo := metadataCountScope(t, "workspace-a", "other", "project-a")
			empty := metadataCountScope(t, "workspace-a", "empty", "project-a")
			nodes := []*basetypes.Node{diagnosticScopedNode(a, "Caller", "main.go"), diagnosticScopedNode(a, "ZeroDegree", "main.go"), diagnosticScopedNode(a2, "OtherProject", "other.go"), diagnosticScopedNode(otherWorkspace, "OtherWorkspace", "foreign.go"), diagnosticScopedNode(otherRepo, "OtherRepo", "foreign.go")}
			unresolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Missing", ScopeID: a.ScopeID}
			unresolved.ID = unresolved.NativeNodeID()
			edges := []*basetypes.Edge{
				{From: nodes[0].ID, To: nodes[1].ID, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
				{From: nodes[0].ID, To: nodes[1].ID, Kind: basetypes.EdgeReads, Origin: basetypes.OriginASTResolved},
				{From: nodes[2].ID, To: nodes[0].ID, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
				{From: nodes[0].ID, To: unresolved.ID, UnresolvedTarget: unresolved.Clone(), Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred},
				{From: nodes[3].ID, To: nodes[3].ID, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
				{From: nodes[4].ID, To: nodes[0].ID, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved, CrossRepo: true},
			}
			require.NoError(t, s.BeginShadowLoadContext(t.Context()))
			require.NoError(t, s.AddShadowBatchContext(t.Context(), nodes, edges))
			require.NoError(t, s.AddShadowBatchContext(t.Context(), nodes[:1], edges[:1]))
			for _, test := range []struct {
				codeScope    scope.CodeScope
				nodes, edges int
			}{{a, 3, 4}, {a2, 3, 4}, {otherWorkspace, 1, 1}, {otherRepo, 1, 1}, {empty, 0, 0}} {
				state := metadataCountState(test.codeScope)
				require.NoError(t, s.AddShadowMetadataContext(t.Context(), nil, state))
				metadataCountAssert(t, s, state, test.nodes, test.edges)
			}
			require.NoError(t, s.FinishShadowLoadContext(t.Context()))
			require.NoError(t, s.BeginShadowLoadForRepoContext(t.Context(), scope.RepositoryScope{WorkspaceID: a.WorkspaceID, RepoPrefix: a.RepoPrefix}))
			require.NoError(t, s.AddShadowBatchContext(t.Context(), nodes[:1], nil))
			require.NoError(t, s.AddShadowMetadataContext(t.Context(), nil, metadataCountState(a)))
			metadataCountAssert(t, s, metadataCountState(a), 1, 0)
			require.NoError(t, s.AbortShadowLoadContext(t.Context()))
			saved, found, err := s.GetRepoIndexStateContext(t.Context(), a.ScopeID)
			require.NoError(t, err)
			require.True(t, found)
			require.Equal(t, 3, saved.NodeCount)
			require.Equal(t, 4, saved.EdgeCount)
			require.NoError(t, s.BeginShadowLoadForRepoContext(t.Context(), scope.RepositoryScope{WorkspaceID: a.WorkspaceID, RepoPrefix: a.RepoPrefix}))
			require.NoError(t, s.AddShadowMetadataContext(t.Context(), nil, metadataCountState(a)))
			metadataCountAssert(t, s, metadataCountState(a), 0, 0)
			require.NoError(t, s.FinishShadowLoadContext(t.Context()))
			saved, found, err = s.GetRepoIndexStateContext(t.Context(), a.ScopeID)
			require.NoError(t, err)
			require.True(t, found)
			require.Zero(t, saved.NodeCount)
			require.Zero(t, saved.EdgeCount)
			other, err := s.GetNodeContext(t.Context(), nodes[3].ID)
			require.NoError(t, err)
			require.Equal(t, nodes[3].ID, other.ID)
		})
	}
}

// TestShadowMetadataCountFailurePreservesTransaction covers cancellation, backend error classification and rollback.
func TestShadowMetadataCountFailurePreservesTransaction(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	codeScope := metadataCountScope(t, "workspace", "repo", "project")
	require.NoError(t, s.RegisterScopeContext(t.Context(), codeScope))
	require.NoError(t, s.BeginShadowLoadContext(t.Context()))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, s.AddShadowMetadataContext(ctx, nil, metadataCountState(codeScope)), context.Canceled)
	require.Nil(t, s.shadowErr)
	_, err = s.shadowTx.Exec(`DROP TABLE edges`)
	require.NoError(t, err)
	err = s.AddShadowMetadataContext(t.Context(), nil, metadataCountState(codeScope))
	require.ErrorIs(t, err, graph_store.ErrBackendUnavailable)
	var backend *graph_store.BackendError
	require.ErrorAs(t, err, &backend)
	require.Equal(t, shadowRepositoryCountsOperation, backend.Op)
	require.ErrorIs(t, s.FinishShadowLoadContext(t.Context()), err)
	require.Nil(t, s.shadowTx)
	var count int
	require.NoError(t, s.db.QueryRow(`SELECT COUNT(*) FROM edges`).Scan(&count))
	require.Zero(t, count)
	_, found, err := s.GetRepoIndexStateContext(t.Context(), codeScope.ScopeID)
	require.NoError(t, err)
	require.False(t, found)
}

// TestShadowMetadataEmptyRepositoryRemainsInvalid preserves the existing validation before any count query.
func TestShadowMetadataEmptyRepositoryRemainsInvalid(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	codeScope := metadataCountScope(t, "workspace", "repo", "project")
	state := metadataCountState(codeScope)
	state.RepoPrefix = ""
	require.NoError(t, s.BeginShadowLoadContext(t.Context()))
	require.ErrorContains(t, s.AddShadowMetadataContext(t.Context(), nil, state), "repository prefix is required")
	require.NoError(t, s.AbortShadowLoadContext(t.Context()))
}
