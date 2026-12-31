package graph_sqlite

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestNodeOrdinalsPersistence checks that a reopened index retains its numbering.
func TestNodeOrdinalsPersistence(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "index.sqlite")
	s, err := Open(path)
	require.NoError(t, err)
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	require.NoError(t, err)
	state := ordinalTestIndexState(scopeID)
	require.NoError(t, s.SetRepoIndexStateContext(ctx, state))
	node := canonicalSQLiteTestNode(&basetypes.Node{
		Kind: basetypes.KindFunction, Name: "A", ScopeID: scopeID,
		WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".",
	})
	node.ID = node.IdentityTarget().InitToNodeID()
	require.NoError(t, s.AddNodeContext(ctx, node))
	require.NoError(t, s.AddNodeContext(ctx, node))
	before, ordinals, err := s.NodeOrdinalsContext(ctx, []string{node.ID, "missing", node.ID})
	require.NoError(t, err)
	require.Equal(t, []int64{1, 0, 1}, ordinals)
	require.NoError(t, s.Close())

	s, err = Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	after, ids, err := s.NodeIDsByOrdinalContext(ctx, []int64{1, 2, 1})
	require.NoError(t, err)
	require.Equal(t, before.Namespace, after.Namespace)
	require.NotEqual(t, before.Snapshot, after.Snapshot)
	require.Equal(t, []string{node.ID, "", node.ID}, ids)
	_, _, err = s.RemoveNodesByIDContext(ctx, []string{node.ID})
	require.NoError(t, err)
	require.NoError(t, s.AddNodeContext(ctx, node))
	_, ids, err = s.NodeIDsByOrdinalContext(ctx, []int64{1, 2})
	require.NoError(t, err)
	require.Equal(t, []string{"", node.ID}, ids)
}

// TestNodeOrdinalsShadowPublication checks preservation and rollback during replacement.
func TestNodeOrdinalsShadowPublication(t *testing.T) {
	ctx := context.Background()
	s, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	repository := scope.RepositoryScope{WorkspaceID: "workspace", RepoPrefix: "repo"}
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	require.NoError(t, err)
	a := canonicalSQLiteTestNode(&basetypes.Node{
		Kind: basetypes.KindFunction, Name: "A", ScopeID: scopeID,
		WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".",
	})
	b := canonicalSQLiteTestNode(&basetypes.Node{
		Kind: basetypes.KindFunction, Name: "B", ScopeID: scopeID,
		WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".",
	})
	a.ID = a.IdentityTarget().InitToNodeID()
	b.ID = b.IdentityTarget().InitToNodeID()
	require.NoError(t, s.AddNodeContext(ctx, a))
	require.NoError(t, s.AddNodeContext(ctx, b))
	require.NoError(t, s.SetRepoIndexStateContext(ctx, ordinalTestIndexState(scopeID)))
	require.NoError(t, s.BeginShadowLoadForRepoContext(ctx, repository))
	require.NoError(t, s.AbortShadowLoadContext(ctx))
	_, ids, err := s.NodeIDsByOrdinalContext(ctx, []int64{1, 2})
	require.NoError(t, err)
	require.Equal(t, []string{a.ID, b.ID}, ids)

	require.NoError(t, s.BeginShadowLoadForRepoContext(ctx, repository))
	require.NoError(t, s.AddShadowBatchContext(ctx, []*basetypes.Node{b}, nil))
	require.NoError(t, s.AddShadowMetadataContext(ctx, nil, ordinalTestIndexState(scopeID)))
	require.NoError(t, s.FinishShadowLoadContext(ctx))
	require.NoError(t, s.AddNodeContext(ctx, a))
	_, ids, err = s.NodeIDsByOrdinalContext(ctx, []int64{1, 2, 3})
	require.NoError(t, err)
	require.Equal(t, []string{"", b.ID, a.ID}, ids)
}

// ordinalTestIndexState builds the required current analysis contract for the test repository.
func ordinalTestIndexState(scopeID string) graph_store.RepoIndexState {
	return graph_store.RepoIndexState{
		ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".",
		AnalysisContractSnapshot: analysiscontract.ContractSnapshot(),
	}
}

// TestNodeOrdinalsOverflowRollsBack verifies the node row and watermark roll back together.
func TestNodeOrdinalsOverflowRollsBack(t *testing.T) {
	ctx := context.Background()
	s, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	_, err = s.db.Exec(`UPDATE codeindex_meta SET node_ordinal_high=9223372036854775806 WHERE id=1`)
	require.NoError(t, err)
	require.Error(t, s.AddBatchContext(ctx, []*basetypes.Node{
		{ID: "first", Kind: basetypes.KindFunction},
		{ID: "overflow", Kind: basetypes.KindFunction},
	}, nil))
	var nodes, ordinals int
	var high int64
	require.NoError(t, s.db.QueryRow(`SELECT (SELECT COUNT(*) FROM nodes), (SELECT COUNT(*) FROM node_ordinals), node_ordinal_high FROM codeindex_meta WHERE id=1`).Scan(&nodes, &ordinals, &high))
	require.Zero(t, nodes)
	require.Zero(t, ordinals)
	require.Equal(t, int64(9223372036854775806), high)
}
