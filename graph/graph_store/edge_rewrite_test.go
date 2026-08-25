package graph_store_test

import (
	"context"
	"errors"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type failingReindexStore struct {
	*graph_memory.Graph
}

func (s *failingReindexStore) ReindexEdgesContext(context.Context, []graph_store.EdgeReindex) error {
	return errors.New("reindex failed")
}

type rewriteTrackingStore struct {
	*graph_memory.Graph
	batchCalls  int
	singleCalls int
}

func (s *rewriteTrackingStore) ReindexEdgeByKeyContext(ctx context.Context, oldKey basetypes.EdgeKey, edge *basetypes.Edge) error {
	s.singleCalls++
	return s.Graph.ReindexEdgeByKeyContext(ctx, oldKey, edge)
}

func (s *rewriteTrackingStore) ReindexEdgesContext(ctx context.Context, batch []graph_store.EdgeReindex) error {
	s.batchCalls++
	return s.Graph.ReindexEdgesContext(ctx, batch)
}

// TestRewriteEdgeTargetUpdatesIndexes verifies that unified rewriting cleans old in-edges and establishes new in-edges simultaneously.
func TestRewriteEdgeTargetUpdatesIndexes(t *testing.T) {
	graph := graph_memory.New()
	edge := &basetypes.Edge{From: "caller", To: "old", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 2}
	require.NoError(t, graph.AddEdgeContext(context.Background(), edge))
	changed, err := graph_store.RewriteEdgeTarget(context.Background(), graph, edge, "new")
	require.NoError(t, err)
	require.True(t, changed)
	require.Empty(t, graph_testutil.InEdges(t, context.Background(), graph, "old"))
	require.Len(t, graph_testutil.InEdges(t, context.Background(), graph, "new"), 1)
	require.Equal(t, "new", graph_testutil.OutEdges(t, context.Background(), graph, "caller")[0].To)
	require.NoError(t, graph.VerifyEdgeIdentities())
}

// TestRetargetEdgeNoOp verifies that empty or identical targets produce no reindex task.
func TestRetargetEdgeNoOp(t *testing.T) {
	edge := &basetypes.Edge{From: "caller", To: "same", Kind: basetypes.EdgeCalls}
	tests := []struct {
		name  string
		newTo string
	}{
		{name: "same target", newTo: "same"},
		{name: "empty target", newTo: ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, changed := graph_store.RetargetEdge(edge, test.newTo)
			require.False(t, changed)
		})
	}
}

// TestRewriteEdgeTargetUsesTransactionalBatch verifies that single-edge rewrites use the backend batch contract.
func TestRewriteEdgeTargetUsesTransactionalBatch(t *testing.T) {
	store := &rewriteTrackingStore{Graph: graph_memory.New()}
	edge := &basetypes.Edge{From: "caller", To: "old", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 4}
	require.NoError(t, store.AddEdgeContext(context.Background(), edge))

	changed, err := graph_store.RewriteEdgeTarget(context.Background(), store, edge, "new")
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, 1, store.batchCalls)
	require.Zero(t, store.singleCalls)
}

func TestRewriteEdgeTargetRestoresTargetOnFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	graph := graph_memory.New()
	edge := &basetypes.Edge{From: "caller", To: "old", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 5}
	require.NoError(t, graph.AddEdgeContext(context.Background(), edge))

	changed, err := graph_store.RewriteEdgeTarget(ctx, graph, edge, "new")
	require.Error(t, err)
	require.False(t, changed)
	require.Equal(t, "old", edge.To)
	require.Equal(t, "old", graph_testutil.OutEdges(t, context.Background(), graph, "caller")[0].To)
}

func TestEnsureResolvedTargetFallbackRollsBackNodeOnRewriteFailure(t *testing.T) {
	base := graph_memory.New()
	store := &failingReindexStore{Graph: base}
	edge := &basetypes.Edge{From: "caller", To: "old", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 7}
	require.NoError(t, store.AddEdgeContext(context.Background(), edge))
	node := &basetypes.Node{Kind: basetypes.KindFunction, Name: "target", FilePath: "target.go"}
	node.InitID()
	changed, err := graph_store.EnsureResolvedTargetAndRetargetEdge(context.Background(), store, node, edge)
	require.Error(t, err)
	require.False(t, changed)
	got, err := graph_store.ReadNodeStrict(context.Background(), store, node.ID)
	require.NoError(t, err)
	require.Nil(t, got)
}
