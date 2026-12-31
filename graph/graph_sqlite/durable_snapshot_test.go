package graph_sqlite

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestDurableSnapshotReopen checks pinned, committed, aborted, and reopened generations.
func TestDurableSnapshotReopen(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "index.sqlite")
	store, err := Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	initial, err := store.DurableSnapshotContext(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, initial.InstanceID)
	require.Len(t, initial.Generation, 32)
	scope := readSessionTestScope(t)
	require.NoError(t, store.SetRepoIndexStateContext(ctx, graph_store.RepoIndexState{ScopeID: scope.ScopeID, WorkspaceID: scope.WorkspaceID, RepoPrefix: scope.RepoPrefix, ProjectID: scope.ProjectID, AnalysisContractSnapshot: analysiscontract.ContractSnapshot()}))
	node := func(name string) *basetypes.Node {
		return canonicalSQLiteTestNode(&basetypes.Node{Kind: basetypes.KindFunction, Name: name, FilePath: name + ".go", ScopeID: scope.ScopeID, WorkspaceID: scope.WorkspaceID, RepoPrefix: scope.RepoPrefix, ProjectID: scope.ProjectID})
	}
	require.NoError(t, store.AddNodeContext(ctx, node("before")))
	before, err := store.DurableSnapshotContext(ctx)
	require.NoError(t, err)
	require.Equal(t, initial.InstanceID, before.InstanceID)
	require.NotEqual(t, initial.Generation, before.Generation)

	var pinned graph_store.DurableSnapshotReader
	require.NoError(t, store.WithContextReadSession(ctx, func(reader graph_store.ContextReader) error {
		pinned = reader.(graph_store.DurableSnapshotReader)
		require.NoError(t, store.AddNodeContext(ctx, node("after")))
		read, err := pinned.DurableSnapshotContext(ctx)
		require.NoError(t, err)
		require.Equal(t, before, read)
		return nil
	}))
	_, err = pinned.DurableSnapshotContext(ctx)
	require.ErrorIs(t, err, graph_store.ErrContextReadSessionClosed)

	committed, err := store.DurableSnapshotContext(ctx)
	require.NoError(t, err)
	require.NotEqual(t, before.Generation, committed.Generation)
	require.NoError(t, store.BeginShadowLoadContext(ctx))
	require.NoError(t, store.AddShadowBatchContext(ctx, []*basetypes.Node{node("discarded")}, nil))
	require.NoError(t, store.AbortShadowLoadContext(ctx))
	afterAbort, err := store.DurableSnapshotContext(ctx)
	require.NoError(t, err)
	require.Equal(t, committed, afterAbort)

	require.NoError(t, store.Seal(ctx))
	reopened, err := OpenReadOnly(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, reopened.Close()) })
	read, err := reopened.DurableSnapshotContext(ctx)
	require.NoError(t, err)
	require.Equal(t, committed, read)

	_, err = reopened.DurableSnapshotContext(nil)
	require.ErrorIs(t, err, graph_store.ErrNilContext)
}

// TestDurableGenerationFailureRollsBackFacts checks that revision failure cannot leave committed graph writes.
func TestDurableGenerationFailureRollsBackFacts(t *testing.T) {
	ctx := t.Context()
	store, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	before, err := store.DurableSnapshotContext(ctx)
	require.NoError(t, err)
	_, err = store.db.Exec(`CREATE TRIGGER reject_graph_generation BEFORE UPDATE OF graph_generation ON codeindex_meta
		BEGIN SELECT RAISE(ABORT, 'fixture generation failure'); END`)
	require.NoError(t, err)
	err = store.AddNodeContext(ctx, &basetypes.Node{ID: "rollback"})
	require.ErrorContains(t, err, "fixture generation failure")
	node, err := store.GetNodeContext(ctx, "rollback")
	require.NoError(t, err)
	require.Nil(t, node)
	after, err := store.DurableSnapshotContext(ctx)
	require.NoError(t, err)
	require.Equal(t, before, after)
}
