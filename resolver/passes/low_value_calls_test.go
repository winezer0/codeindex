package passes

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/callfilter"
	"github.com/winezer0/parser/basetypes"
)

var errRemoveEdges = errors.New("remove edges failed")

type failingRemovalGraph struct {
	*graph_memory.Graph
}

func (g *failingRemovalGraph) RemoveEdgesByKeyContext(context.Context, []basetypes.EdgeKey) (int, error) {
	return 0, errRemoveEdges
}

func TestRemoveFilteredCallsPropagatesBackendError(t *testing.T) {
	ctx := context.Background()
	g := &failingRemovalGraph{Graph: graph_memory.New()}
	edges, filtered := addCleanupFixture(t, ctx, g)

	_, err := RemoveFilteredCalls(ctx, g, filtered)
	require.ErrorIs(t, err, errRemoveEdges)
	remaining, err := graph_store.ReadAllEdgesStrict(ctx, g)
	require.NoError(t, err)
	require.Len(t, remaining, len(edges))
}

func TestRemoveFilteredCallsMemorySQLiteParity(t *testing.T) {
	ctx := context.Background()
	backends := []struct {
		name  string
		graph func(t *testing.T) graph_store.ContextGraphWriter
	}{
		{name: "memory", graph: func(*testing.T) graph_store.ContextGraphWriter { return graph_memory.New() }},
		{name: "sqlite", graph: func(t *testing.T) graph_store.ContextGraphWriter {
			store, err := graph_sqlite.Open(t.TempDir() + "/filter.sqlite")
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, store.Close()) })
			return store
		}},
	}

	var expected map[basetypes.EdgeKey]struct{}
	for _, backend := range backends {
		backend := backend
		t.Run(backend.name, func(t *testing.T) {
			g := backend.graph(t)
			edges, filtered := addCleanupFixture(t, ctx, g)
			_, err := RemoveFilteredCalls(ctx, g, filtered)
			require.NoError(t, err)
			remaining, err := graph_store.ReadAllEdgesStrict(ctx, g)
			require.NoError(t, err)
			got := edgeKeySet(remaining)
			if expected == nil {
				expected = got
			} else {
				require.Equal(t, expected, got)
			}
			require.Len(t, edges, 5)
			require.Len(t, got, 2)
		})
	}
}

func addCleanupFixture(t *testing.T, ctx context.Context, g graph_store.ContextGraphWriter) ([]*basetypes.Edge, []FilteredCall) {
	t.Helper()
	target := basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "Printf", PkgName: "fmt",
		Language: basetypes.LanguageGo, IsResolved: true,
	}.ToNodeID()
	edges := []*basetypes.Edge{
		{From: "caller", To: target, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 10},
		{From: "arg", To: target, Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 10},
		{From: target, To: "result", Kind: basetypes.EdgeReturnsTo, SourceFile: "main.go", Line: 10, Meta: map[string]any{basetypes.MetaReturnsToCall: true}},
		{From: "other-arg", To: "other-target", Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 10},
		{From: "caller", To: "other", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 11},
	}
	for _, edge := range edges {
		require.NoError(t, g.AddEdgeContext(ctx, edge))
	}
	filter, err := callfilter.LoadEmbedded()
	require.NoError(t, err)
	match, ok := filter.MatchCall(edges[0])
	require.True(t, ok)
	return edges, []FilteredCall{{Key: basetypes.EdgeKeyOf(edges[0]), Match: match}}
}

func edgeKeySet(edges []*basetypes.Edge) map[basetypes.EdgeKey]struct{} {
	keys := make(map[basetypes.EdgeKey]struct{}, len(edges))
	for _, edge := range edges {
		if edge != nil {
			keys[basetypes.EdgeKeyOf(edge)] = struct{}{}
		}
	}
	return keys
}
