package dataflow

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type coveredOpaqueResult struct {
	call  conservativeCallKey
	value string
	slot  int
}

// opaqueResultIdentity requires the complete actual occurrence and return slot.
func opaqueResultIdentity(edge *basetypes.Edge) (coveredOpaqueResult, bool) {
	fact := basetypes.DataflowFactFromEdge(edge)
	key := conservativeKey(edge)
	return coveredOpaqueResult{key, edge.To, fact.ReturnIndex}, fact.HasReturnIndex &&
		key.owner != "" && key.site != "" && key.file != "" && key.line > 0 && key.column > 0
}

// removeCoveredOpaqueResults indexes admitted model dependencies and removes superseded complete-return fallback facts.
func (pass *conservativeCalls) removeCoveredOpaqueResults(ctx context.Context, calls []conservativeInvocation) error {
	covered := map[coveredOpaqueResult]bool{}
	for _, call := range calls {
		for _, result := range call.results {
			if key, valid := opaqueResultIdentity(result); valid && pass.covered[basetypes.StableEdgeSignature(result)] {
				covered[key] = true
			}
		}
	}
	edges, err := graph_store.ReadEdgesByKindStrict(ctx, pass.graph, basetypes.EdgeValueFlow)
	if err != nil {
		return err
	}
	var keys []basetypes.EdgeKey
	pass.modeled = map[basetypes.EdgeKey]*basetypes.Edge{}
	for edge := range edges {
		if err := ctx.Err(); err != nil {
			return err
		}
		if model, _ := edge.Meta[basetypes.MetaContentModel].(string); model != "" {
			pass.modeled[basetypes.EdgeKeyOf(edge)] = edge
		}
		if edge.Origin != basetypes.OriginASTInferred || edge.Meta[basetypes.MetaValueAssumption] != basetypes.ValueAssumptionOpaqueCall {
			continue
		}
		if key, valid := opaqueResultIdentity(edge); valid && covered[key] {
			keys = append(keys, basetypes.EdgeKeyOf(edge))
		}
	}
	if len(keys) == 0 {
		return nil
	}
	_, err = pass.graph.RemoveEdgesByKeyContext(ctx, keys)
	return err
}

// retainModeledDependency keeps an already executed effect's provenance when the same binding also needs opaque fallback.
// Incomplete models still retain candidate proof and cannot discharge return uncertainty.
func (pass *conservativeCalls) retainModeledDependency(edge *basetypes.Edge) {
	modeled := pass.modeled[basetypes.EdgeKeyOf(edge)]
	if modeled == nil || basetypes.DataflowEdgeIdentity(modeled) != basetypes.DataflowEdgeIdentity(edge) {
		return
	}
	edge.Meta = graph_store.CloneEdge(modeled).Meta
	edge.Meta[basetypes.MetaCandidate] = true
	edge.Meta[basetypes.MetaValueProof] = basetypes.ValueProofCandidate
	edge.Meta[basetypes.MetaValueAssumption] = basetypes.ValueAssumptionOpaqueCall
	delete(edge.Meta, basetypes.MetaIndependentReturn)
	delete(edge.Meta, basetypes.MetaCallableParameterCandidate)
	delete(edge.Meta, basetypes.MetaRefContext)
}
