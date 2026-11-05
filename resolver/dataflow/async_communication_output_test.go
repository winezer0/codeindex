package dataflow

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestRetireAsyncCallbackHandleInputKeepsUnrelatedEffects(t *testing.T) {
	graph := graph_memory.New()
	ctx := t.Context()
	for _, item := range []struct {
		id, owner, site, occurrence string
		slot                        int
	}{
		{"match", "caller", "site", "occurrence", 1},
		{"owner", "other", "site", "occurrence", 1},
		{"site", "caller", "other", "occurrence", 1},
		{"occurrence", "caller", "site", "other", 1},
		{"slot", "caller", "site", "occurrence", 2},
	} {
		node := &basetypes.Node{ID: item.id, Kind: basetypes.KindLocal, Name: item.id, Meta: map[string]any{
			basetypes.MetaCallerCallable: item.owner, basetypes.MetaCallSiteID: item.site,
			basetypes.MetaOccurrenceID: item.occurrence, basetypes.MetaOutputArgument: item.slot,
		}}
		require.NoError(t, graph.AddNodeContext(ctx, node))
		require.NoError(t, graph.AddEdgeContext(ctx, &basetypes.Edge{Kind: basetypes.EdgeValueFlow, From: "callback", To: item.id, Meta: map[string]any{basetypes.MetaValueAssumption: basetypes.ValueAssumptionOpaqueOutput}}))
	}
	call := &basetypes.Edge{From: "caller", Meta: map[string]any{basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occurrence"}}
	callback := &basetypes.Edge{From: "callback"}
	incomplete := *call
	incomplete.Meta = map[string]any{basetypes.MetaCallSiteID: "site"}
	require.NoError(t, retireAsyncCallbackHandleInput(ctx, graph, &incomplete, callback, 1))
	edges, err := graph_store.ReadOutEdgesStrict(ctx, graph, "callback")
	require.NoError(t, err)
	require.Len(t, edges, 5)
	require.NoError(t, retireAsyncCallbackHandleInput(ctx, graph, call, callback, 1))
	edges, err = graph_store.ReadOutEdgesStrict(ctx, graph, "callback")
	require.NoError(t, err)
	require.Len(t, edges, 4)
	for _, edge := range edges {
		require.NotEqual(t, "match", edge.To)
	}
}
