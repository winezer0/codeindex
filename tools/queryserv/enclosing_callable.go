package queryserv

import (
	"context"

	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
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

// FindEnclosingCallableByRange resolves the narrowest callable containing a source range.
func (s *Service) FindEnclosingCallableByRange(ctx context.Context, req toolscontract.EnclosingCallableRangeRequest) (toolscontract.EnclosingCallableResult, error) {
	if req.FilePath == "" || req.StartLine <= 0 {
		return toolscontract.EnclosingCallableResult{}, toolscontract.ErrEmptyQuery
	}
	endLine := req.EndLine
	if endLine < req.StartLine {
		endLine = req.StartLine
	}
	nodes, err := readFileNodes(ctx, s.store, req.FilePath)
	if err != nil {
		return toolscontract.EnclosingCallableResult{}, err
	}
	filter := toolscontract.ScopeFilter{
		WorkspaceID: req.WorkspaceID, RepoPrefix: req.RepoPrefix, ProjectID: req.ProjectID,
		ScopeID: req.ScopeID, Package: req.Package, Language: req.Language,
	}
	callable := narrowestContainingCallable(filterNodesByScope(nodes, filter), req.StartLine, endLine)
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
		if result == nil || node.EndLine-node.StartLine < result.EndLine-result.StartLine ||
			(node.EndLine-node.StartLine == result.EndLine-result.StartLine && node.ID < result.ID) {
			result = node
		}
	}
	return result
}
