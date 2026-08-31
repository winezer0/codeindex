package query

import (
	"context"

	toolscontract "github.com/winezer0/codeindex/tools/contract"
	"github.com/winezer0/parser/basetypes"
)

// GetEnclosingCallable resolves a graph node to the narrowest callable containing it.
func (s *Service) GetEnclosingCallable(ctx context.Context, req toolscontract.EnclosingCallableRequest) (toolscontract.EnclosingCallableResult, error) {
	target, err := s.resolveNodeWithFilter(ctx, req.ID, toolscontract.ScopeFilter{})
	if err != nil {
		return toolscontract.EnclosingCallableResult{}, err
	}
	if basetypes.IsCallableNodeKind(target.Kind) {
		return toolscontract.EnclosingCallableResult{Callable: nodeInfo(target)}, nil
	}
	if target.FilePath == "" || target.StartLine <= 0 {
		return toolscontract.EnclosingCallableResult{}, toolscontract.ErrNodeNotFound
	}
	nodes, err := readFileNodes(ctx, s.store, target.FilePath)
	if err != nil {
		return toolscontract.EnclosingCallableResult{}, err
	}
	callable := narrowestContainingCallable(nodes, target.StartLine, target.EndLine)
	if callable == nil {
		return toolscontract.EnclosingCallableResult{}, toolscontract.ErrNodeNotFound
	}
	return toolscontract.EnclosingCallableResult{Callable: nodeInfo(callable)}, nil
}

func narrowestContainingCallable(nodes []*basetypes.Node, start, end int) *basetypes.Node {
	if end < start {
		end = start
	}
	var result *basetypes.Node
	for _, node := range nodes {
		if node == nil || !basetypes.IsCallableNodeKind(node.Kind) || node.StartLine <= 0 || node.EndLine < end || node.StartLine > start {
			continue
		}
		if result == nil || node.EndLine-node.StartLine < result.EndLine-result.StartLine {
			result = node
		}
	}
	return result
}
