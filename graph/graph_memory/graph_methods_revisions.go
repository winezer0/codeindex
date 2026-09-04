package graph_memory

// EdgeIdentityRevisions returns the cumulative number of edge identity changes with provenance
// information over the graph's lifetime. The count is driven by both SetEdgeProvenance and AddEdge
// updating edges in place; the value is monotonically increasing and never decrements.
// Even when a full reindex causes edges to be destroyed and recreated, this counter does not roll back.
// Exposed to the graph statistics module as an observation metric for detecting frequent provenance changes.
func (g *Graph) EdgeIdentityRevisions() int {
	return int(g.edgeIdentityRevisions.Load())
}
