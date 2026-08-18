package graph_memory

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

// DeadCodeCandidates in-memory implementation: filters suspected dead code nodes.
// Iterates over nodes of specified kinds, filtering out those with valid in-edges,
// ultimately yielding dead code candidate nodes with no valid references.
// The in-memory side uses full traversal plus edge filtering; the disk backend can
// batch-filter via a single query to avoid loading complete in-edge data.
func (g *Graph) DeadCodeCandidatesContext(ctx context.Context, allowedNodeKinds []basetypes.NodeKind, allowedInEdgeKinds map[basetypes.NodeKind][]basetypes.EdgeKind) ([]*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	if len(allowedNodeKinds) == 0 {
		return nil, nil
	}
	// Build a per-kind set so the inner loop can match against a map
	// instead of re-scanning the allowlist slice for every edge.
	allowedSet := make(map[basetypes.NodeKind]map[basetypes.EdgeKind]struct{}, len(allowedNodeKinds))
	for _, k := range allowedNodeKinds {
		set := make(map[basetypes.EdgeKind]struct{}, len(allowedInEdgeKinds[k]))
		for _, ek := range allowedInEdgeKinds[k] {
			set[ek] = struct{}{}
		}
		allowedSet[k] = set
	}

	var out []*basetypes.Node
	for _, k := range allowedNodeKinds {
		allowed, hasAllow := allowedSet[k]
		anyKindCounts := !hasAllow || len(allowed) == 0
		for n := range g.nodesByKind(k) {
			if n == nil {
				continue
			}
			incoming := g.getInEdges(n.ID)
			dead := true
			for _, e := range incoming {
				if e == nil {
					continue
				}
				if anyKindCounts {
					dead = false
					break
				}
				if _, ok := allowed[e.Kind]; ok {
					dead = false
					break
				}
			}
			if dead {
				out = append(out, n)
			}
		}
	}
	return out, contextErr(ctx)
}
