package graph_memory

import (
	"github.com/winezer0/parser/basetypes"
)

// GetFileSubGraph returns the subgraph (nodes + associated edges) for a given file.
// The in-memory side is a reference implementation: it traverses using the file index and the
// node outgoing/incoming edge indexes. The logic matches the engine's fallback query path.
// Once wrapped as a unified method, disk-backed implementations can merge the full traversal
// into a single query.
func (g *Graph) GetFileSubGraph(filePath string) ([]*basetypes.Node, []*basetypes.Edge) {
	if filePath == "" {
		return nil, nil
	}
	nodes := g.GetFileNodes(filePath)
	if len(nodes) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(nodes))
	for _, n := range nodes {
		if n != nil && n.ID != "" {
			ids = append(ids, n.ID)
		}
	}
	outByID := g.GetOutEdgesByNodeIDs(ids)
	inByID := g.GetInEdgesByNodeIDs(ids)
	type edgeKey struct {
		from string
		to   string
		kind basetypes.EdgeKind
	}
	seen := make(map[edgeKey]struct{}, 2*len(ids))
	edges := make([]*basetypes.Edge, 0, 2*len(ids))
	add := func(e *basetypes.Edge) {
		if e == nil {
			return
		}
		k := edgeKey{from: e.From, to: e.To, kind: e.Kind}
		if _, ok := seen[k]; ok {
			return
		}
		seen[k] = struct{}{}
		edges = append(edges, e)
	}
	for _, id := range ids {
		for _, e := range outByID[id] {
			add(e)
		}
		for _, e := range inByID[id] {
			add(e)
		}
	}
	return nodes, edges
}

// GetFileSubGraphCounts returns the node and edge counts of a given file's subgraph.
// The in-memory side directly reuses the GetFileSubGraph result and takes the total edge count.
// The node index query itself is already constant-time.
// This interface primarily exists to align with storage layer capabilities: disk-backed implementations
// can skip assembling entity data and return only the counts to optimize performance.
func (g *Graph) GetFileSubGraphCounts(filePath string) ([]*basetypes.Node, int) {
	nodes, edges := g.GetFileSubGraph(filePath)
	return nodes, len(edges)
}
