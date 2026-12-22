package traverse

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// profileAdjacency selects only profile-direction inputs; all subsequent evidence and path checks remain canonical.
func (v *GraphView) profileAdjacency(ctx context.Context, ids []string, profile basetypes.FlowProfile, reverse, opposite bool) (map[string][]*basetypes.Edge, error) {
	query := graph_store.AdjacencyQuery{NodeIDs: ids, Incoming: reverse != opposite}
	// Relation admits even unknown kinds; empty/unknown profiles retain the raw read contract.
	if profile != "" && profile != basetypes.FlowRelation {
		direction := basetypes.FlowForward
		if opposite {
			direction = basetypes.FlowReverse
		}
		for _, kind := range basetypes.FlowKinds(basetypes.FlowRelation) {
			if basetypes.FlowDirOf(profile, kind) == direction {
				query.Kinds = append(query.Kinds, kind)
			}
		}
	}
	return graph_store.ReadAdjacencyStrict(ctx, v.contextReader, query)
}
