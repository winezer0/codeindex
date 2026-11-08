package traverse

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type edgeCatalogDelta struct {
	extra   []*basetypes.Edge
	removed map[string]string
	updates map[string][]*basetypes.Edge
}

// QueryEdgesContext merges occurrence-aware overlay changes into a bounded persisted catalog window.
func (r *factsOverlayReader) QueryEdgesContext(ctx context.Context, query graph_store.EdgeQuery) ([]*basetypes.Edge, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	reader, ok := r.base.(graph_store.ContextEdgeQueryReader)
	if !ok {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	delta, err := r.catalogEdgeDelta(ctx, query)
	if err != nil {
		return nil, err
	}
	query.Offset = max(query.Offset, 0)
	baseQuery := query
	baseQuery.Offset = max(query.Offset-len(delta.extra), 0)
	if query.Limit > 0 {
		changes := len(delta.extra) + len(delta.removed)
		baseQuery.Limit = min(query.Limit, int(^uint(0)>>1)-changes) + changes
	}
	base, err := reader.QueryEdgesContext(ctx, baseQuery)
	if err != nil {
		return nil, err
	}
	before := removedBeforeWindow(base, delta.removed)
	selected := make([]*basetypes.Edge, 0, len(base)+len(delta.extra))
	for _, edge := range base {
		key := basetypes.EdgeOverlayIdentity(edge)
		if _, removed := delta.removed[key]; removed {
			continue
		}
		merged := mergeOverlayEdges([]*basetypes.Edge{edge}, delta.updates[key])
		selected = append(selected, merged...)
	}
	selected = append(selected, delta.extra...)
	sort.SliceStable(selected, func(i, j int) bool {
		return graph_store.EdgeQueryOrderKey(selected[i]) < graph_store.EdgeQueryOrderKey(selected[j])
	})
	start := min(query.Offset-baseQuery.Offset+before, len(selected))
	end := len(selected)
	if query.Limit > 0 {
		end = start + min(query.Limit, end-start)
	}
	return selected[start:end], ctx.Err()
}

// removedBeforeWindow accounts for filtered base occurrences before the fetched SQL window.
func removedBeforeWindow(base []*basetypes.Edge, removed map[string]string) int {
	if len(base) == 0 {
		return len(removed)
	}
	first, count := graph_store.EdgeQueryOrderKey(base[0]), 0
	for _, key := range removed {
		if key < first {
			count++
		}
	}
	return count
}

// catalogEdgeDelta reads only adjacency touched by overlay facts, never the whole persisted graph.
// The catalog window is bounded; the strict endpoint-adjacency reads retain their native cost contract.
func (r *factsOverlayReader) catalogEdgeDelta(ctx context.Context, query graph_store.EdgeQuery) (edgeCatalogDelta, error) {
	base, err := r.catalogIncidentEdges(ctx)
	if err != nil {
		return edgeCatalogDelta{}, err
	}
	ids := make(map[string]bool)
	for _, edge := range append(append([]*basetypes.Edge(nil), base...), r.allEdges...) {
		ids[edge.From], ids[edge.To] = true, true
	}
	nodeIDs := make([]string, 0, len(ids))
	for id := range ids {
		nodeIDs = append(nodeIDs, id)
	}
	sort.Strings(nodeIDs)
	baseNodes, err := r.base.GetNodesByIDsContext(ctx, nodeIDs)
	if err != nil {
		return edgeCatalogDelta{}, err
	}
	nodes, err := r.GetNodesByIDsContext(ctx, nodeIDs)
	if err != nil {
		return edgeCatalogDelta{}, err
	}
	delta := edgeCatalogDelta{removed: make(map[string]string), updates: make(map[string][]*basetypes.Edge)}
	byStructure := make(map[string][]*basetypes.Edge)
	for _, edge := range base {
		key := basetypes.EdgeStructuralIdentity(edge)
		byStructure[key] = append(byStructure[key], edge)
		if graph_store.EdgeMatchesQuery(edge, baseNodes, query) && !graph_store.EdgeMatchesQuery(edge, nodes, query) {
			delta.removed[basetypes.EdgeOverlayIdentity(edge)] = graph_store.EdgeQueryOrderKey(edge)
		}
	}
	for _, edge := range r.allEdges {
		if err := ctx.Err(); err != nil {
			return edgeCatalogDelta{}, err
		}
		if !graph_store.EdgeMatchesQuery(edge, nodes, query) {
			continue
		}
		if !recordCatalogConflicts(edge, byStructure[basetypes.EdgeStructuralIdentity(edge)], delta.updates) {
			delta.extra = append(delta.extra, edge)
		}
	}
	delta.extra = mergeOverlayEdges(nil, delta.extra)
	return delta, nil
}

// recordCatalogConflicts reuses native overlay merging for candidate annotations on existing facts.
func recordCatalogConflicts(edge *basetypes.Edge, base []*basetypes.Edge, updates map[string][]*basetypes.Edge) bool {
	found := false
	for _, stored := range base {
		if !basetypes.EdgeOverlayConflict(stored, edge) {
			continue
		}
		key := basetypes.EdgeOverlayIdentity(stored)
		updates[key] = append(updates[key], edge)
		found = true
	}
	return found
}

// catalogIncidentEdges obtains only outgoing overlay owners and incoming materialized-node relations.
func (r *factsOverlayReader) catalogIncidentEdges(ctx context.Context) ([]*basetypes.Edge, error) {
	outIDs, inIDs := make([]string, 0, len(r.out)), make([]string, 0, len(r.byID))
	for id := range r.out {
		outIDs = append(outIDs, id)
	}
	for id := range r.byID {
		inIDs = append(inIDs, id)
	}
	sort.Strings(outIDs)
	sort.Strings(inIDs)
	out, err := graph_store.ReadOutEdgesByNodeIDsStrict(ctx, r.base, outIDs)
	if err != nil {
		return nil, err
	}
	in, err := graph_store.ReadInEdgesByNodeIDsStrict(ctx, r.base, inIDs)
	if err != nil {
		return nil, err
	}
	seen, result := make(map[string]bool), make([]*basetypes.Edge, 0)
	for _, batch := range []map[string][]*basetypes.Edge{out, in} {
		for _, edges := range batch {
			result = appendCatalogIncidentEdges(result, edges, seen)
		}
	}
	return result, nil
}

// appendCatalogIncidentEdges keeps each stored occurrence once across incoming and outgoing reads.
func appendCatalogIncidentEdges(result, edges []*basetypes.Edge, seen map[string]bool) []*basetypes.Edge {
	for _, edge := range edges {
		key := basetypes.EdgeOverlayIdentity(edge)
		if !seen[key] {
			seen[key] = true
			result = append(result, edge)
		}
	}
	return result
}
