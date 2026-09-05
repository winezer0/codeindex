package traverse

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
)

// CollectResultNodesContext captures path and seed-candidate nodes in one reader snapshot.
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
	for _, path := range result.Paths {
		for _, id := range path.Nodes {
			add(id)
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

func cloneResultNodes(nodes map[string]*basetypes.Node) map[string]*basetypes.Node {
	if len(nodes) == 0 {
		return nil
	}
	result := make(map[string]*basetypes.Node, len(nodes))
	for id, node := range nodes {
		if node == nil {
			continue
		}
		copyNode := *node
		if node.ArgCount != nil {
			arity := *node.ArgCount
			if node.ArgCount.Max != nil {
				max := *node.ArgCount.Max
				arity.Max = &max
			}
			copyNode.ArgCount = &arity
		}
		if node.Meta != nil {
			copyNode.Meta = make(map[string]any, len(node.Meta))
			for key, value := range node.Meta {
				copyNode.Meta[key] = value
			}
		}
		result[id] = &copyNode
	}
	return result
}
