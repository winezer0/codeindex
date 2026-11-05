package dataflow

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// retireAsyncCallbackHandleInput removes only the superseded direct callback-to-handle alternative.
func retireAsyncCallbackHandleInput(ctx context.Context, graph graph_store.ContextGraphWriter, call, callback *basetypes.Edge, handle int) error {
	fact := basetypes.DataflowFactFromEdge(call)
	if callback == nil || fact.CallSiteID == "" || fact.OccurrenceID == "" {
		return nil
	}
	edges, err := graph_store.ReadOutEdgesStrict(ctx, graph, callback.From)
	if err != nil {
		return err
	}
	for _, edge := range edges {
		if edge.Kind != basetypes.EdgeValueFlow || edge.Meta[basetypes.MetaValueAssumption] != basetypes.ValueAssumptionOpaqueOutput {
			continue
		}
		node, err := graph_store.ReadNodeStrict(ctx, graph, edge.To)
		if err != nil {
			return err
		}
		if node == nil || node.Meta[basetypes.MetaCallerCallable] != call.From || node.Meta[basetypes.MetaCallSiteID] != fact.CallSiteID || node.Meta[basetypes.MetaOccurrenceID] != fact.OccurrenceID {
			continue
		}
		position := basetypes.DataflowFactFromEdge(&basetypes.Edge{Meta: map[string]any{basetypes.MetaArgIndex: node.Meta[basetypes.MetaOutputArgument]}}).ArgIndex
		if position == handle {
			if _, err := graph.RemoveEdgesByKeyContext(ctx, []basetypes.EdgeKey{basetypes.EdgeKeyOf(edge)}); err != nil {
				return err
			}
		}
	}
	return nil
}
