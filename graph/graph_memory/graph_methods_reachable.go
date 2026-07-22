package graph_memory

import (
	"github.com/winezer0/parser/basetypes"
)

// ReachableForwardByKinds performs forward reachability traversal by specified edge kinds (in-memory reference implementation).
// Starting from initial seed nodes, performs layer-by-layer BFS breadth-first search, traversing only edges of specified kinds.
// The in-memory side implements traversal purely via in-memory sets and slices; the disk backend can merge the entire BFS
// logic into a single variable-length matching query to optimize execution efficiency.
func (g *Graph) ReachableForwardByKinds(seeds []string, kinds []basetypes.EdgeKind) map[string]bool {
	if len(seeds) == 0 {
		return nil
	}
	covered := make(map[string]bool, len(seeds))
	frontier := make([]string, 0, len(seeds))
	for _, id := range seeds {
		if id == "" || covered[id] {
			continue
		}
		covered[id] = true
		frontier = append(frontier, id)
	}
	if len(kinds) == 0 {
		return covered
	}
	allowed := make(map[basetypes.EdgeKind]struct{}, len(kinds))
	for _, k := range kinds {
		allowed[k] = struct{}{}
	}
	for len(frontier) > 0 {
		next := frontier[:0:0]
		for _, id := range frontier {
			for _, e := range g.GetOutEdges(id) {
				if e == nil {
					continue
				}
				if _, ok := allowed[e.Kind]; !ok {
					continue
				}
				if !covered[e.To] {
					covered[e.To] = true
					next = append(next, e.To)
				}
			}
		}
		frontier = next
	}
	return covered
}
