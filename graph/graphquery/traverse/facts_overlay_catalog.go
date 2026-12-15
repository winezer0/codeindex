package traverse

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// QueryNodesContext merges a bounded persisted page with overlay-only nodes in canonical order.
// Existing node identity fields remain authoritative in the base; only completeness metadata is merged.
func (r *factsOverlayReader) QueryNodesContext(ctx context.Context, query graph_store.NodeQuery) ([]*basetypes.Node, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	reader, ok := r.base.(graph_store.ContextNodeQueryReader)
	if !ok {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	extra, err := r.catalogExtraNodes(ctx, query)
	if err != nil {
		return nil, err
	}
	query.Offset = max(query.Offset, 0)
	baseQuery := query
	baseQuery.Offset = max(query.Offset-len(extra), 0)
	if query.Limit > 0 {
		// Saturate direct storage requests; public catalog requests already have a fixed page cap.
		baseQuery.Limit = min(query.Limit, int(^uint(0)>>1)-len(extra)) + len(extra)
	}
	base, err := reader.QueryNodesContext(ctx, baseQuery)
	if err != nil {
		return nil, err
	}
	// Use only the admitted overlay-only nodes; merged base nodes retain their canonical filters.
	selected := make([]*basetypes.Node, 0, len(base)+len(extra))
	for _, node := range base {
		if query.IdentityOnly {
			selected = append(selected, node)
			continue
		}
		merged, err := mergeOverlayNode(node, r.byID[node.ID])
		if err != nil {
			return nil, err
		}
		selected = append(selected, merged)
	}
	selected = append(selected, extra...)
	sort.SliceStable(selected, func(i, j int) bool { return graph_store.NodeQueryLessFor(query, selected[i], selected[j]) })
	start := min(query.Offset-baseQuery.Offset, len(selected))
	end := len(selected)
	if query.Limit > 0 {
		end = start + min(query.Limit, end-start)
	}
	page := selected[start:end]
	if query.IdentityOnly {
		for i, node := range page {
			page[i] = graph_store.CatalogNodeIdentity(node)
		}
	}
	return page, ctx.Err()
}

// catalogExtraNodes admits only new matching identities, without scanning the persisted graph.
func (r *factsOverlayReader) catalogExtraNodes(ctx context.Context, query graph_store.NodeQuery) ([]*basetypes.Node, error) {
	ids := make([]string, 0, len(r.allNodes))
	for _, node := range r.allNodes {
		ids = append(ids, node.ID)
	}
	existing, err := r.base.GetNodesByIDsContext(ctx, ids)
	if err != nil {
		return nil, err
	}
	extra := make([]*basetypes.Node, 0, len(ids))
	for _, node := range r.allNodes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if existing[node.ID] == nil && graph_store.NodeMatchesQuery(node, query) {
			extra = append(extra, node)
		}
	}
	return extra, nil
}
