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

// removeCoveredOpaqueResults removes stale fallback facts after exact call-target refinement.
func (pass *conservativeCalls) removeCoveredOpaqueResults(ctx context.Context, calls []conservativeInvocation) error {
	covered := map[coveredOpaqueResult]bool{}
	for _, call := range calls {
		for _, result := range call.results {
			if key, valid := opaqueResultIdentity(result); valid && pass.covered[basetypes.StableEdgeSignature(result)] {
				covered[key] = true
			}
		}
	}
	if len(covered) == 0 {
		return nil
	}
	edges, err := graph_store.ReadEdgesByKindStrict(ctx, pass.graph, basetypes.EdgeValueFlow)
	if err != nil {
		return err
	}
	var keys []basetypes.EdgeKey
	for edge := range edges {
		if err := ctx.Err(); err != nil {
			return err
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
