package graphquery

import (
	"sort"

	"github.com/winezer0/parser/basetypes"
)

func enumerateShortestPaths(sourceID, targetID string, best int, forward, reverse map[string]int, forwardParents, reverseNext map[string][]*basetypes.Edge, maxPaths int) []CallPath {
	if best == 0 {
		return []CallPath{{Nodes: []string{sourceID}}}
	}
	meets := make([]string, 0)
	for id, left := range forward {
		if right, ok := reverse[id]; ok && left+right == best {
			meets = append(meets, id)
		}
	}
	if len(meets) == 0 {
		return nil
	}
	sort.Strings(meets)
	left := make([]CallPath, 0, maxPaths)
	var buildLeft func(string, []string, []*basetypes.Edge)
	buildLeft = func(id string, nodes []string, edges []*basetypes.Edge) {
		if len(left) >= maxPaths {
			return
		}
		if id == sourceID {
			reversedNodes := append([]string(nil), nodes...)
			reversedEdges := append([]*basetypes.Edge(nil), edges...)
			reverseStrings(reversedNodes)
			reverseEdges(reversedEdges)
			left = append(left, CallPath{Nodes: reversedNodes, Edges: reversedEdges, RelationContexts: relationContexts(reversedEdges)})
			return
		}
		parents := append([]*basetypes.Edge(nil), forwardParents[id]...)
		sort.SliceStable(parents, func(i, j int) bool { return edgeSortKey(parents[i]) < edgeSortKey(parents[j]) })
		for _, edge := range parents {
			if edge == nil || forward[edge.From]+1 != forward[id] || !shortestPrefix(forward, reverse, id, best) {
				continue
			}
			buildLeft(edge.From, append(nodes, edge.From), append(edges, edge))
		}
	}
	for _, meet := range meets {
		buildLeft(meet, []string{meet}, nil)
		if len(left) >= maxPaths {
			break
		}
	}

	paths := make([]CallPath, 0, maxPaths)
	for _, base := range left {
		var buildRight func(string, []string, []*basetypes.Edge)
		buildRight = func(id string, nodes []string, edges []*basetypes.Edge) {
			if len(paths) >= maxPaths {
				return
			}
			if id == targetID {
				copiedEdges := append([]*basetypes.Edge(nil), edges...)
				paths = append(paths, CallPath{Nodes: append([]string(nil), nodes...), Edges: copiedEdges, RelationContexts: relationContexts(copiedEdges)})
				return
			}
			nextEdges := append([]*basetypes.Edge(nil), reverseNext[id]...)
			sort.SliceStable(nextEdges, func(i, j int) bool { return edgeSortKey(nextEdges[i]) < edgeSortKey(nextEdges[j]) })
			for _, edge := range nextEdges {
				if edge == nil || reverse[edge.To]+1 != reverse[id] || !shortestSuffix(forward, reverse, id, best) {
					continue
				}
				buildRight(edge.To, append(nodes, edge.To), append(edges, edge))
			}
		}
		buildRight(base.Nodes[len(base.Nodes)-1], base.Nodes, base.Edges)
	}
	return paths
}

func relationContexts(edges []*basetypes.Edge) []RelationContext {
	if len(edges) == 0 {
		return nil
	}
	contexts := make([]RelationContext, len(edges))
	for index, edge := range edges {
		contexts[index] = relationContext(edge)
	}
	return contexts
}

func shortestPrefix(forward, reverse map[string]int, id string, best int) bool {
	left, ok := forward[id]
	if !ok || left > best {
		return false
	}
	if right, exists := reverse[id]; exists {
		return left+right == best
	}
	return id != "" && left <= best
}

func shortestSuffix(forward, reverse map[string]int, id string, best int) bool {
	right, ok := reverse[id]
	if !ok || right > best {
		return false
	}
	if left, exists := forward[id]; exists {
		return left+right == best
	}
	return id != "" && right <= best
}

func reverseStrings(values []string) {
	for i, j := 0, len(values)-1; i < j; i, j = i+1, j-1 {
		values[i], values[j] = values[j], values[i]
	}
}

func reverseEdges(values []*basetypes.Edge) {
	for i, j := 0, len(values)-1; i < j; i, j = i+1, j-1 {
		values[i], values[j] = values[j], values[i]
	}
}

func appendCallPathUnique(items []string, value string) []string {
	for _, item := range items {
		if item == value {
			return items
		}
	}
	return append(items, value)
}

func intPointer(value int) *int {
	return &value
}
