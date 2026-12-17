package graph_memory

import (
	"context"
	"reflect"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/edgemutation"
)

// tryMetadataGraphRewrite avoids copying unrelated graph facts for a sparse
// metadata-only rewrite. If any structural field changes, use the existing
// detached graph rewrite. The old node and edge objects remain unchanged.
func (g *Graph) tryMetadataGraphRewrite(ctx context.Context, rewrite graph_store.GraphRewrite) (bool, error) {
	if g == nil || len(rewrite.Nodes)+len(rewrite.Edges.Replacements) == 0 ||
		len(rewrite.RemoveNodeIDs)+len(rewrite.Edges.RemoveKeys)+len(rewrite.Edges.UpsertEdges) != 0 {
		return false, nil
	}
	if err := contextErr(ctx); err != nil {
		return true, err
	}

	g.lockAllWrite()
	defer g.unlockAllWrite()
	if err := contextErr(ctx); err != nil {
		return true, err
	}
	if g.edgeMutGen.Load() != rewrite.ExpectedRevision {
		return true, graph_store.ErrGraphRevisionConflict
	}

	existing := make(map[string]*basetypes.Node, len(rewrite.Nodes))
	nodes := make([]*basetypes.Node, 0, len(rewrite.Nodes))
	for _, node := range rewrite.Nodes {
		if node == nil {
			return false, nil
		}
		old := g.shardFor(node.ID).nodes[node.ID]
		if old == nil {
			return false, nil
		}
		next := graph_store.CloneNode(node)
		existing[node.ID] = old
		nodes = append(nodes, next)
	}
	if err := graph_store.ValidateGraphRewriteNodes(nodes, existing); err != nil {
		return true, err
	}
	if err := g.validateNodesForWrite(nodes); err != nil {
		return true, err
	}
	for _, next := range nodes {
		prev := *existing[next.ID]
		check := *next
		basetypes.NormalizeNodeLocation(&check)
		prev.Meta, check.Meta = nil, nil
		if !reflect.DeepEqual(prev, check) {
			return false, nil
		}
	}

	prepared, err := edgemutation.Prepare(rewrite.Edges)
	if err != nil {
		return true, err
	}
	edges := edgemutation.NewEdges(prepared)
	if err := g.validateEdgesForWrite(edges); err != nil {
		return true, err
	}
	if err := g.validateMutationEndpointsLocked(edges); err != nil {
		return true, err
	}
	stored, err := g.prepareMutationRemovalsLocked(edgemutation.OldKeys(prepared))
	if err != nil {
		return true, err
	}
	for i, item := range stored {
		if item.edge == nil {
			return false, nil
		}
		to := g.shardFor(item.key.To)
		incoming := to.inEdges[item.key.To]
		position, ok := to.inEdgeIdx[item.key.To][basetypes.HashEdgeKey(item.key)]
		if !ok || position < 0 || position >= len(incoming) || incoming[position] != item.edge {
			return false, nil
		}
		previous := *item.edge
		next := *prepared.Replacements[i].New
		if basetypes.EdgeKeyOf(&previous) != item.key || basetypes.EdgeKeyOf(&next) != item.key {
			return false, nil
		}
		previous.Meta, next.Meta = nil, nil
		if !reflect.DeepEqual(previous, next) {
			return false, nil
		}
	}
	if err := contextErr(ctx); err != nil {
		return true, err
	}

	for _, node := range nodes {
		g.addNodeLocked(g.shardFor(node.ID), node)
	}
	for i, item := range stored {
		g.replaceMetadataEdgeLocked(item, prepared.Replacements[i].New)
	}
	// Publish one new projection. Retain existing identity invalidation for reindexes.
	if len(stored) > 0 {
		g.edgeIdentityRevisions.Add(1)
	}
	g.edgeMutGen.Add(1)
	return true, nil
}

// replaceMetadataEdgeLocked changes both adjacency values without merging or
// mutating the old edge. The revision-bound stage already verified identity.
func (g *Graph) replaceMetadataEdgeLocked(stored storedMutationEdge, edge *basetypes.Edge) {
	from, to := g.shardFor(stored.key.From), g.shardFor(stored.key.To)
	hash := basetypes.HashEdgeKey(stored.key)
	out := from.outEdgeIdx[stored.key.From][hash]
	in := to.inEdgeIdx[stored.key.To][hash]
	from.outEdges[stored.key.From][out] = edge
	to.inEdges[stored.key.To][in] = edge
	from.repoEdgeReplace(stored.repo, stored.edge, edge)
}
