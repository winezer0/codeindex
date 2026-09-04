package graph_sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

func TestContextReaderMatchesMemoryProvider(t *testing.T) {
	dir := t.TempDir()
	sqliteStore, err := Open(filepath.Join(dir, "context.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sqliteStore.Close()) })
	memoryStore := graph_memory.New()
	nodes := []*basetypes.Node{
		{ID: "from", Kind: basetypes.KindFunction, Name: "From", FilePath: "a.go", Language: basetypes.LanguageGo},
		{ID: "to", Kind: basetypes.KindFunction, Name: "To", FilePath: "b.go", Language: basetypes.LanguageGo},
	}
	edges := []*basetypes.Edge{{From: "from", To: "to", Kind: basetypes.EdgeCalls, SourceFile: "a.go", Line: 7, Vias: []string{"test"}}}
	memoryStore.AddBatchContext(context.Background(), nodes, edges)
	for _, node := range nodes {
		sqliteStore.AddNodeContext(context.Background(), node)
	}
	sqliteStore.AddEdgeContext(context.Background(), edges[0])
	ctx := context.Background()
	memoryNode, memoryErr := memoryStore.GetNodeContext(ctx, "from")
	sqliteNode, sqliteErr := sqliteStore.GetNodeContext(ctx, "from")
	require.NoError(t, memoryErr)
	require.NoError(t, sqliteErr)
	require.Equal(t, memoryNode, sqliteNode)
	memoryNodes, memoryErr := memoryStore.GetNodesByIDsContext(ctx, []string{"from", "to", "missing"})
	sqliteNodes, sqliteErr := sqliteStore.GetNodesByIDsContext(ctx, []string{"from", "to", "missing"})
	require.NoError(t, memoryErr)
	require.NoError(t, sqliteErr)
	require.Equal(t, memoryNodes, sqliteNodes)
	memoryOut, memoryErr := memoryStore.GetOutEdgesContext(ctx, "from")
	sqliteOut, sqliteErr := sqliteStore.GetOutEdgesContext(ctx, "from")
	require.NoError(t, memoryErr)
	require.NoError(t, sqliteErr)
	require.Equal(t, memoryOut, sqliteOut)
}

func TestSQLitePreservesSameLineEdgesAtDifferentColumns(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "source-column.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })

	ctx := context.Background()
	for _, col := range []int{4, 17} {
		require.NoError(t, store.AddEdgeContext(ctx, &basetypes.Edge{
			From: "caller", To: "callee", Kind: basetypes.EdgeCalls,
			SourceFile: "main.go", Line: 8, SourceCol: col,
		}))
	}
	edges, err := store.GetOutEdgesContext(ctx, "caller")
	require.NoError(t, err)
	require.Len(t, edges, 2)
	require.ElementsMatch(t, []int{4, 17}, []int{edges[0].SourceCol, edges[1].SourceCol})
}
func TestAddEdgeContextRejectsProjectionEdge(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "projection.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	err = store.AddEdgeContext(context.Background(), &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeMethodDispatchTo})
	require.ErrorIs(t, err, graph_store.ErrProjectionEdgePersistence)
}

// TestMutationContextRejectsProjectionEdgesAcrossWritePaths protects SQLite mutation boundaries.
func TestMutationContextRejectsProjectionEdgesAcrossWritePaths(t *testing.T) {
	ctx := context.Background()
	projectionKinds := []basetypes.EdgeKind{
		basetypes.EdgeMethodDispatchTo,
		basetypes.EdgeRouteToHandler,
		basetypes.EdgeAccessesField,
		basetypes.EdgeCoveredBy,
	}
	for _, kind := range projectionKinds {
		t.Run(string(kind), func(t *testing.T) {
			edge := &basetypes.Edge{From: "a", To: "b", Kind: kind}
			oldKey := basetypes.EdgeKeyOf(edge)
			for _, test := range []struct {
				name string
				call func(*Store) error
			}{
				{"add-batch", func(store *Store) error { return store.AddBatchContext(ctx, nil, []*basetypes.Edge{edge}) }},
				{"set-provenance", func(store *Store) error {
					_, err := store.SetEdgeProvenanceContext(ctx, edge, basetypes.OriginLSPResolved)
					return err
				}},
				{"persist-attributes", func(store *Store) error { return store.PersistEdgeAttributesContext(ctx, edge) }},
				{"reindex", func(store *Store) error { return store.ReindexEdgeByKeyContext(ctx, oldKey, edge) }},
				{"reindex-batch", func(store *Store) error {
					return store.ReindexEdgesContext(ctx, []graph_store.EdgeReindex{{Edge: edge, OldKey: &oldKey}})
				}},
				{"provenance-batch", func(store *Store) error {
					_, err := store.SetEdgeProvenanceBatchContext(ctx, []graph_store.EdgeProvenanceUpdate{{Edge: edge}})
					return err
				}},
			} {
				t.Run(test.name, func(t *testing.T) {
					store, err := Open(filepath.Join(t.TempDir(), "projection-paths.sqlite"))
					require.NoError(t, err)
					t.Cleanup(func() { require.NoError(t, store.Close()) })
					require.ErrorIs(t, test.call(store), graph_store.ErrProjectionEdgePersistence)
				})
			}
		})
	}
}
func TestProjectionRevisionChangesAfterMutation(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "revision.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	before, err := store.ProjectionRevisionContext(context.Background())
	require.NoError(t, err)
	require.NoError(t, store.AddNodeContext(context.Background(), &basetypes.Node{ID: "node"}))
	after, err := store.ProjectionRevisionContext(context.Background())
	require.NoError(t, err)
	require.Greater(t, after, before)
	edge := &basetypes.Edge{From: "node", To: "target", Kind: basetypes.EdgeCalls}
	require.NoError(t, store.AddEdgeContext(context.Background(), edge))
	before, err = store.ProjectionRevisionContext(context.Background())
	require.NoError(t, err)
	changed, err := store.SetEdgeProvenanceContext(context.Background(), edge, basetypes.OriginLSPResolved)
	require.NoError(t, err)
	require.True(t, changed)
	after, err = store.ProjectionRevisionContext(context.Background())
	require.NoError(t, err)
	require.Greater(t, after, before)
}
func TestContextReaderRejectsCancellation(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(filepath.Join(dir, "cancel.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = store.GetNodeContext(ctx, "missing")
	require.True(t, errors.Is(err, context.Canceled))
	_, err = store.GetNodesByIDsContext(ctx, []string{"missing"})
	require.True(t, errors.Is(err, context.Canceled))
	_, err = store.GetOutEdgesContext(ctx, "missing")
	require.True(t, errors.Is(err, context.Canceled))
	_, err = store.GetInEdgesContext(ctx, "missing")
	require.True(t, errors.Is(err, context.Canceled))
}
func TestContextReaderEmptyBatchMatchesSynchronousResult(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(filepath.Join(dir, "empty.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	got, err := store.GetNodesByIDsContext(context.Background(), nil)
	require.NoError(t, err)
	require.Nil(t, got)
	require.Equal(t, graph_testutil.NodesByIDs(t, context.Background(), store, nil), got)
}
func TestContextReaderCancellationWhileWaitingForSQLiteConnection(t *testing.T) {
	store, err := Open(":memory:")
	require.NoError(t, err)
	defer func() { require.NoError(t, store.Close()) }()
	store.db.SetMaxOpenConns(1)
	held, err := store.db.Conn(context.Background())
	require.NoError(t, err)
	defer func() { require.NoError(t, held.Close()) }()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err = store.GetNodeContext(ctx, "missing")
	require.ErrorIs(t, err, context.DeadlineExceeded)
}
func TestContextReaderReturnsSQLiteErrorAfterClose(t *testing.T) {
	store, err := Open(":memory:")
	require.NoError(t, err)
	require.NoError(t, store.Close())
	_, err = store.GetOutEdgesContext(context.Background(), "missing")
	require.ErrorIs(t, err, graph_store.ErrBackendUnavailable)
	require.Contains(t, err.Error(), "sqlite/query_edges")
}
func TestContextReaderRejectsNilContext(t *testing.T) {
	store, err := Open(":memory:")
	require.NoError(t, err)
	defer func() { require.NoError(t, store.Close()) }()
	_, err = store.GetNodeContext(nil, "missing")
	require.ErrorIs(t, err, graph_store.ErrNilContext)
}
