package entrypoint

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// ResolveNodes classifies caller-bounded nodes without scanning unrelated entry catalogs.
// The caller owns the snapshot and charges these nodes to its traversal work budget.
func (r *Resolver) ResolveNodes(ctx context.Context, req toolscontract.FindEntrypointsRequest, ids []string) ([]toolscontract.EntrypointFinding, error) {
	ids = uniqueStrings(ids)
	if len(ids) == 0 {
		return nil, ctx.Err()
	}
	lookup, err := r.store.GetNodesByIDsContext(ctx, ids)
	if err != nil {
		return nil, wrapBackendError("entrypoint_selected_nodes", err)
	}
	rows, err := graph_store.ReadOutEdgesByNodeIDsStrict(ctx, r.store, ids)
	if err != nil {
		return nil, wrapBackendError("entrypoint_selected_relations", err)
	}
	var nodes []*basetypes.Node
	var provides, annotated []*basetypes.Edge
	for _, id := range ids {
		if node := lookup[id]; node != nil {
			nodes = append(nodes, node)
		}
		for _, edge := range rows[id] {
			if edge == nil {
				continue
			}
			switch edge.Kind {
			case basetypes.EdgeProvides:
				provides = append(provides, edge)
			case basetypes.EdgeAnnotated:
				annotated = append(annotated, edge)
			}
		}
	}
	return r.resolveNodeFacts(ctx, req, nodes, provides, annotated)
}
