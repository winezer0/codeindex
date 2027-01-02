package pathcontext

import (
	"context"

	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
)

// Query returns complete callable source for prioritized path nodes.
func (s *Service) Query(ctx context.Context, req toolscontract.PathContextRequest) (toolscontract.PathContextResult, error) {
	flow, err := s.resolveFlow(ctx, req)
	if err != nil {
		return toolscontract.PathContextResult{}, err
	}
	result := toolscontract.PathContextResult{Flow: flow}
	maxCallables := positiveOr(req.MaxCallables, defaultMaxCallables)
	maxBytes := positiveOr(req.MaxSourceBytes, defaultMaxSourceBytes)
	seen := make(map[string]int)
	relations := nodeRelations(flow, req.SourceIDs, req.SinkIDs)
	for _, nodeID := range prioritizedNodeIDs(flow, req.SourceIDs, req.SinkIDs) {
		resolved, resolveErr := s.callable.GetEnclosingCallable(ctx, toolscontract.EnclosingCallableRequest{ID: nodeID})
		if resolveErr != nil {
			result.Omissions = append(result.Omissions, toolscontract.CallableOmission{NodeID: nodeID, Reason: "callable_not_resolved"})
			continue
		}
		callable := resolved.Callable
		if index, ok := seen[callable.ID]; ok {
			result.Callables[index].Relations = appendUnique(result.Callables[index].Relations, relations[nodeID]...)
			continue
		}
		if len(result.Callables) >= maxCallables {
			result.Omissions = append(result.Omissions, toolscontract.CallableOmission{NodeID: callable.ID, Reason: "callable_budget"})
			result.Truncated = true
			continue
		}
		lines := callable.EndLine - callable.StartLine + 1
		if callable.FilePath == "" || callable.StartLine <= 0 || lines <= 0 {
			result.Omissions = append(result.Omissions, toolscontract.CallableOmission{NodeID: callable.ID, Reason: "source_range_missing"})
			continue
		}
		read, readErr := s.source.ReadFile(ctx, toolscontract.ReadFileRequest{FilePath: callable.FilePath, StartLine: callable.StartLine, EndLine: callable.EndLine, MaxLines: lines, AllowedPaths: req.AllowedPaths})
		if readErr != nil {
			result.Omissions = append(result.Omissions, toolscontract.CallableOmission{NodeID: callable.ID, Reason: "source_read_failed"})
			continue
		}
		if read.StartLine != callable.StartLine || read.EndLine != callable.EndLine {
			result.Omissions = append(result.Omissions, toolscontract.CallableOmission{NodeID: callable.ID, Reason: "whole_callable_unavailable"})
			result.Truncated = true
			continue
		}
		if result.SourceBytes+len(read.Content) > maxBytes {
			result.Omissions = append(result.Omissions, toolscontract.CallableOmission{NodeID: callable.ID, Reason: "source_byte_budget"})
			result.Truncated = true
			continue
		}
		result.Callables = append(result.Callables, toolscontract.CallableSource{SnapshotDigest: read.SnapshotDigest, Callable: callable, Content: read.Content, Untrusted: true, Relations: appendUnique(nil, relations[nodeID]...)})
		seen[callable.ID] = len(result.Callables) - 1
		result.SourceBytes += len(read.Content)
	}
	return result, nil
}

func (s *Service) resolveFlow(ctx context.Context, req toolscontract.PathContextRequest) (toolscontract.FlowPathResult, error) {
	if req.Flow != nil {
		return *req.Flow, nil
	}
	if req.Query == nil {
		return toolscontract.FlowPathResult{}, toolscontract.ErrEmptyQuery
	}
	return s.flow.QueryFlowPaths(ctx, *req.Query)
}

func positiveOr(value, fallback int) int {
	if value > 0 {
		return value
	}
	return fallback
}
