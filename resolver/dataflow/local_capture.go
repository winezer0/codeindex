package dataflow

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// materializeLocalCaptureInvocation binds captured returns to their actual in-scope invocation.
func materializeLocalCaptureInvocation(ctx context.Context, graph graph_store.ContextGraphWriter, result *basetypes.Edge) error {
	caller, _ := result.Meta[basetypes.MetaCallerCallable].(string)
	site, _ := result.Meta[basetypes.MetaCallSiteID].(string)
	occurrence, _ := result.Meta[basetypes.MetaOccurrenceID].(string)
	if caller == "" || site == "" || occurrence == "" || basetypes.CallableCreatorFromEdge(result).Valid() {
		return nil
	}
	owned, err := localCaptureOwnedBy(ctx, graph, result.From, caller)
	if err != nil || !owned {
		return err
	}
	returns, err := graph_store.ReadInEdgesStrict(ctx, graph, result.From)
	if err != nil {
		return err
	}
	for _, value := range returns {
		if value.Kind != basetypes.EdgeValueFlow || value.Meta[basetypes.MetaReturnPosition] == nil || value.Meta[basetypes.MetaCallableCaptureInvocation] == true {
			continue
		}
		owned, err := localCaptureOwnedBy(ctx, graph, value.From, caller)
		if err != nil {
			return err
		}
		if owned {
			if err := addLocalCaptureInvocation(ctx, graph, result, value); err != nil {
				return err
			}
		}
	}
	return nil
}

// localCaptureOwnedBy requires actual graph ownership rather than matching a name or source line.
func localCaptureOwnedBy(ctx context.Context, graph graph_store.ContextReader, value, owner string) (bool, error) {
	edges, err := graph_store.ReadOutEdgesStrict(ctx, graph, value)
	if err != nil {
		return false, err
	}
	for _, edge := range edges {
		if (edge.Kind == basetypes.EdgeMemberOf || edge.Kind == basetypes.EdgeParamOf) && edge.To == owner {
			return true, nil
		}
	}
	return false, nil
}

// addLocalCaptureInvocation preserves the real call site without inventing an explicit parameter slot.
func addLocalCaptureInvocation(ctx context.Context, graph graph_store.ContextGraphWriter, result, value *basetypes.Edge) error {
	edge := *value
	edge.Meta = graphcopy.CloneMeta(result.Meta)
	delete(edge.Meta, basetypes.MetaReturnsToCall)
	edge.Meta[basetypes.MetaCallableCaptureInvocation] = true
	edge.Meta[basetypes.MetaCalleeTarget] = result.From
	edge.Meta[basetypes.MetaReturnPosition] = value.Meta[basetypes.MetaReturnPosition]
	edge.Meta[basetypes.MetaValueProof] = basetypes.ValueProofCandidate
	edge.Meta[basetypes.MetaValueAssumption] = basetypes.ValueAssumptionDeferredCapture
	edge.SourceFile, edge.Line, edge.SourceCol = result.SourceFile, result.Line, result.SourceCol
	edge.Origin = basetypes.OriginASTInferred
	return graph.AddEdgeContext(ctx, &edge)
}
