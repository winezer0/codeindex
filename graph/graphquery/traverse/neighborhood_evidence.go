package traverse

import "github.com/winezer0/parser/basetypes"

// neighborhoodEvidence keeps adjacency independently of leaf-path enumeration.
type neighborhoodEvidence struct {
	edges map[string][]*basetypes.Edge
	seen  map[string]map[basetypes.EdgeKey]bool
}

// newNeighborhoodEvidence avoids accumulating graph evidence for pair-only queries.
func newNeighborhoodEvidence(enabled bool) neighborhoodEvidence {
	if !enabled {
		return neighborhoodEvidence{}
	}
	return neighborhoodEvidence{edges: make(map[string][]*basetypes.Edge), seen: make(map[string]map[basetypes.EdgeKey]bool)}
}

// observe records only the scoped, binding-filtered, budget-admitted relations.
func (n neighborhoodEvidence) observe(root string, edges []*basetypes.Edge) {
	if n.edges == nil {
		return
	}
	if n.seen[root] == nil {
		n.seen[root] = make(map[basetypes.EdgeKey]bool)
		n.edges[root] = nil
	}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		key := basetypes.EdgeKeyOf(edge)
		if !n.seen[root][key] {
			n.seen[root][key] = true
			n.edges[root] = append(n.edges[root], edge)
		}
	}
}
