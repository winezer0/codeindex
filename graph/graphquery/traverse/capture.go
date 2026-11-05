package traverse

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
)

// CollectResultNodesContext captures path, incomplete-boundary and seed nodes in one reader snapshot.
func CollectResultNodesContext(
	ctx context.Context,
	reader graph_store.ContextNodeReader,
	result QueryResult,
	candidateGroups ...[]graphquery.SeedCandidate,
) (map[string]*basetypes.Node, error) {
	if reader == nil {
		return nil, nil
	}
	nodes, err := reader.GetNodesByIDsContext(ctx, resultNodeIDs(result, candidateGroups...))
	if err != nil {
		return nil, err
	}
	return cloneResultNodes(nodes), nil
}

// resultNodeIDs retains evidence identities even when no complete path was materialized.
func resultNodeIDs(result QueryResult, candidateGroups ...[]graphquery.SeedCandidate) []string {
	ids := make([]string, 0)
	seen := make(map[string]struct{})
	add := func(id string) {
		if id == "" {
			return
		}
		if _, exists := seen[id]; exists {
			return
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	for _, paths := range [][]Path{result.Paths, result.BoundaryPaths} {
		for _, path := range paths {
			for _, id := range path.Nodes {
				add(id)
			}
		}
	}
	for _, gap := range result.Gaps {
		for _, id := range []string{gap.From, gap.To, gap.BreakpointNodeID} {
			add(id)
		}
		for _, id := range gap.PrefixNodeIDs {
			add(id)
		}
		if gap.BoundaryEdge != nil {
			add(gap.BoundaryEdge.From)
			add(gap.BoundaryEdge.To)
		}
	}
	for _, candidates := range candidateGroups {
		for _, candidate := range candidates {
			if candidate.Node != nil {
				add(candidate.Node.ID)
			}
		}
	}
	return ids
}

// cloneResultNodes detaches all mutable node fields through the shared graph copy contract.
func cloneResultNodes(nodes map[string]*basetypes.Node) map[string]*basetypes.Node {
	if len(nodes) == 0 {
		return nil
	}
	result := make(map[string]*basetypes.Node, len(nodes))
	for id, node := range nodes {
		if node == nil {
			continue
		}
		result[id] = graph_store.CloneNode(node)
	}
	return result
}
