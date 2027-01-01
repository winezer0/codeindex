package graph_store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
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

func TestPrepareRetargetEdgeDoesNotMutateSource(t *testing.T) {
	edge := &basetypes.Edge{From: "caller", To: "old", Kind: basetypes.EdgeCalls}
	reindex, changed := graph_store.PrepareRetargetEdge(edge, "new")
	require.True(t, changed)
	require.Equal(t, "old", edge.To)
	require.Equal(t, "new", reindex.Edge.To)
	require.Same(t, edge, reindex.Original)
}

func TestRetargetEdgeSynchronizesCanonicalResolutionState(t *testing.T) {
	resolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "target", IsResolved: true}.ToNodeID()
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "target"}
	edge := &basetypes.Edge{From: "caller", Kind: basetypes.EdgeCalls, ResolutionState: basetypes.ResolutionUnresolved}
	edge.SetTarget(unresolved)
	_, changed := graph_store.RetargetEdge(edge, resolved)
	require.True(t, changed)
	require.Equal(t, basetypes.ResolutionResolved, edge.ResolutionState)
	_, changed = graph_store.RetargetUnresolvedEdge(edge, unresolved)
	require.True(t, changed)
	require.Equal(t, basetypes.ResolutionUnresolved, edge.ResolutionState)
}

func TestNormalizeEdgeReindexesCoalescesWorkingEdgeChain(t *testing.T) {
	edge := &basetypes.Edge{From: "caller", To: "old", Kind: basetypes.EdgeCalls}
	first, changed := graph_store.RetargetEdge(edge, "middle")
	require.True(t, changed)
	second, changed := graph_store.RetargetEdge(edge, "new")
	require.True(t, changed)
	normalized, err := graph_store.NormalizeEdgeReindexes([]graph_store.EdgeReindex{first, second})
	require.NoError(t, err)
	require.Len(t, normalized, 1)
	require.Equal(t, "old", normalized[0].OldKey.To)
	require.Equal(t, "new", normalized[0].Edge.To)
}

func TestNormalizeEdgeReindexesRejectsConflictingReplacements(t *testing.T) {
	first := &basetypes.Edge{From: "caller", To: "old", Kind: basetypes.EdgeCalls}
	second := graphcopy.CloneEdge(first)
	oldKey := basetypes.EdgeKeyOf(first)
	firstReplacement := graphcopy.CloneEdge(first)
	firstReplacement.To = "target-a"
	secondReplacement := graphcopy.CloneEdge(second)
	secondReplacement.To = "target-b"
	_, err := graph_store.NormalizeEdgeReindexes([]graph_store.EdgeReindex{
		{Edge: firstReplacement, OldKey: &oldKey, Original: first},
		{Edge: secondReplacement, OldKey: &oldKey, Original: second},
	})
	require.ErrorContains(t, err, "conflicting edge replacements")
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
	node.InitNodeID()
	changed, err := graph_store.EnsureResolvedTargetAndRetargetEdge(context.Background(), store, node, edge)
	require.Error(t, err)
	require.False(t, changed)
	got, err := graph_store.ReadNodeStrict(context.Background(), store, node.ID)
	require.NoError(t, err)
	require.Nil(t, got)
}

// TestRetargetUnresolvedEdgeKeepsNativeFacts verifies the replacement is a virtual endpoint.
func TestRetargetUnresolvedEdgeKeepsNativeFacts(t *testing.T) {
	edge := &basetypes.Edge{From: "caller", To: "old", Kind: basetypes.EdgeCalls, ResolutionState: basetypes.ResolutionResolved}
	target := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "callback", Language: basetypes.LanguageGo, ScopeID: "scope-a"}
	target.ID = target.NativeNodeID()
	reindex, changed := graph_store.RetargetUnresolvedEdge(edge, target)
	require.True(t, changed)
	require.Equal(t, "old", reindex.OldKey.To)
	require.Equal(t, target.ID, edge.To)
	require.NoError(t, edge.ValidateUnresolvedTarget())
	actual, unresolved := edge.UnresolvedTargetInfo()
	require.True(t, unresolved)
	require.Equal(t, target, actual)
	require.Equal(t, basetypes.ResolutionUnresolved, edge.ResolutionState)
	_, changed = graph_store.RetargetUnresolvedEdge(edge, target)
	require.False(t, changed)
}
