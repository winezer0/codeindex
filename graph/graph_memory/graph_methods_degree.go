package graph_memory

// InDegreeForNodes is the in-memory reference implementation of the InDegreeForNodesNodes functionality.
// It directly iterates over each target's in-edge bucket, using the same arithmetic as the disk backend,
// aggregating results into a single server-side count.
func (g *Graph) InDegreeForNodes(ids []string) map[string]int {
	if len(ids) == 0 {
		return nil
	}
	out := make(map[string]int, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		c := len(g.GetInEdges(id))
		if c == 0 {
			continue
		}
		out[id] = c
	}
	return out
}
