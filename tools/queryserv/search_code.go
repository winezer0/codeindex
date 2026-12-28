package queryserv

import (
	"context"
	"fmt"
	"strings"

	grepcode "github.com/winezer0/codeindex/tools/grepcode"
	searchcode "github.com/winezer0/codeindex/tools/searchcode"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// SearchCode performs graph-aware hybrid code search.
func (s *Service) SearchCode(ctx context.Context, req toolscontract.SearchCodeRequest) ([]toolscontract.CodeSearchHit, error) {
	return s.searchCode(ctx, req, false)
}
func (s *Service) searchCode(ctx context.Context, req toolscontract.SearchCodeRequest, disableTextSearch bool) ([]toolscontract.CodeSearchHit, error) {
	hits, err := s.codeSearcher.Search(ctx, searchcode.Request{
		Query: req.Query, Limit: req.Limit, WorkspaceID: req.WorkspaceID, RepoPrefix: req.RepoPrefix, ProjectID: req.ProjectID, ScopeID: req.ScopeID,
		Package: req.Package, Language: req.Language, Kinds: req.Kinds, DisableTextSearch: disableTextSearch,
	})
	if err != nil {
		if err == searchcode.ErrEmptyQuery {
			return nil, toolscontract.ErrEmptyQuery
		}
		return nil, wrapBackendError("search_code", err)
	}
	result := make([]toolscontract.CodeSearchHit, 0, len(hits))
	for _, hit := range hits {
		result = append(result, toolscontract.CodeSearchHit{
			Node: nodeInfo(hit.Node), Score: hit.Score, MatchStages: hit.MatchStages,
			MatchedTerms: hit.MatchedTerms, InEdges: edgeInfos(hit.InEdges, defaultMaxEdges, nil),
			OutEdges: edgeInfos(hit.OutEdges, defaultMaxEdges, nil),
		})
	}
	return result, nil
}

// GrepCode performs bounded raw text search within the configured repository root.
func (s *Service) GrepCode(ctx context.Context, req toolscontract.GrepCodeRequest) (toolscontract.GrepCodeResult, error) {
	if s.grepSearcher == nil {
		return toolscontract.GrepCodeResult{}, toolscontract.ErrSearchRootRequired
	}
	result, err := s.grepSearcher.Search(ctx, grepcode.Request{
		Pattern: req.Pattern, Path: req.Path, Glob: req.Glob,
		CaseInsensitive: req.CaseInsensitive, MaxResults: req.MaxResults, AllowedPaths: req.AllowedPaths,
	})
	if err != nil {
		return toolscontract.GrepCodeResult{}, err
	}
	out := toolscontract.GrepCodeResult{Truncated: result.Truncated, Matches: make([]toolscontract.GrepCodeMatch, 0, len(result.Matches))}
	for _, match := range result.Matches {
		out.Matches = append(out.Matches, toolscontract.GrepCodeMatch{FilePath: match.FilePath, Line: match.Line, Content: match.Content})
	}
	return out, nil
}

// ReadFile reads a bounded source file through the configured file service.
func (s *Service) ReadFile(ctx context.Context, req toolscontract.ReadFileRequest) (toolscontract.ReadFileResult, error) {
	if s.fileService == nil {
		return toolscontract.ReadFileResult{}, toolscontract.ErrSearchRootRequired
	}
	return s.fileService.ReadFile(ctx, req)
}

// GlobFiles lists bounded repository entries matching a glob pattern.
func (s *Service) GlobFiles(ctx context.Context, req toolscontract.GlobFilesRequest) (toolscontract.GlobFilesResult, error) {
	if s.fileService == nil {
		return toolscontract.GlobFilesResult{}, toolscontract.ErrSearchRootRequired
	}
	return s.fileService.GlobFiles(ctx, req)
}

// GraphQuery executes one bounded symbol, call, or data-flow query.
func (s *Service) GraphQuery(ctx context.Context, req toolscontract.GraphQueryRequest) (toolscontract.GraphQueryResult, error) {
	if err := ctx.Err(); err != nil {
		return toolscontract.GraphQueryResult{}, err
	}
	if strings.TrimSpace(req.Symbol) == "" {
		return toolscontract.GraphQueryResult{}, toolscontract.ErrEmptyQuery
	}
	switch strings.ToLower(strings.TrimSpace(req.QueryType)) {
	case "resolve", "resolve_node":
		result, err := s.GetSymbolContext(ctx, toolscontract.SymbolContextRequest{Query: req.Symbol, WorkspaceID: req.WorkspaceID, RepoPrefix: req.RepoPrefix, ProjectID: req.ProjectID, ScopeID: req.ScopeID, Package: req.Package, Language: req.Language})
		if err != nil {
			return toolscontract.GraphQueryResult{}, err
		}
		return toolscontract.GraphQueryResult{QueryType: "resolve_node", Node: &result.Node}, nil
	case "find_callers":
		result, err := s.FindCallers(ctx, toolscontract.CallQueryRequest{Symbol: req.Symbol, Budget: req.Budget, WorkspaceID: req.WorkspaceID, RepoPrefix: req.RepoPrefix, ProjectID: req.ProjectID, ScopeID: req.ScopeID, Package: req.Package, Language: req.Language, Depth: req.Depth, Confidence: req.Confidence, IncludePotentialCandidates: req.IncludePotentialCandidates, IncludeDynamicCandidates: req.IncludeDynamicCandidates})
		if err != nil {
			return toolscontract.GraphQueryResult{}, err
		}
		return graphQueryCallResult("find_callers", result), nil
	case "find_callees":
		result, err := s.FindCallees(ctx, toolscontract.CallQueryRequest{Symbol: req.Symbol, Budget: req.Budget, WorkspaceID: req.WorkspaceID, RepoPrefix: req.RepoPrefix, ProjectID: req.ProjectID, ScopeID: req.ScopeID, Package: req.Package, Language: req.Language, Depth: req.Depth, Confidence: req.Confidence, IncludePotentialCandidates: req.IncludePotentialCandidates, IncludeDynamicCandidates: req.IncludeDynamicCandidates})
		if err != nil {
			return toolscontract.GraphQueryResult{}, err
		}
		return graphQueryCallResult("find_callees", result), nil
	case "find_taint_paths":
		if strings.TrimSpace(req.Target) == "" {
			return toolscontract.GraphQueryResult{}, toolscontract.ErrEmptyQuery
		}
		filter := requestScopeFilter(req.WorkspaceID, req.RepoPrefix, req.ProjectID, req.ScopeID, req.Package, req.Language)
		source, err := s.resolveNodeSearch(ctx, req.Symbol, filter)
		if err != nil {
			return toolscontract.GraphQueryResult{}, err
		}
		target, err := s.resolveNodeSearch(ctx, req.Target, filter)
		if err != nil {
			return toolscontract.GraphQueryResult{}, err
		}
		flow, err := s.QueryFlowPaths(ctx, toolscontract.FlowPathRequest{
			SourceIDs: []string{source.ID},
			TargetIDs: []string{target.ID},
			FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint,
				WorkspaceID:          req.WorkspaceID,
				RepoPrefix:           req.RepoPrefix,
				ProjectID:            req.ProjectID,
				ScopeID:              req.ScopeID,
				Package:              req.Package,
				Language:             req.Language,
				MaxDepth:             boundedDepth(req.Depth, req.Budget.MaxDepth),
				Limit:                req.Budget.MaxPaths,
				ScanBudget:           req.Budget.MaxEdges,
				MaxNodes:             req.Budget.MaxNodes,
				MaxStates:            req.Budget.MaxStates,
				MaxNodeOccurrences:   req.Budget.MaxNodeOccurrences,
				MaxFanout:            req.Budget.MaxFanout,
				MaxCandidateBranches: req.Budget.MaxCandidates,
				Confidence:           req.Confidence,
				SourceReturnIndexes:  req.SourceReturnIndexes,
				TargetArgIndexes:     req.TargetArgIndexes,
			},
		})
		if err != nil {
			return toolscontract.GraphQueryResult{}, err
		}
		return toolscontract.GraphQueryResult{
			QueryType: "find_taint_paths", Paths: flow.Paths,
			PotentialPaths: flow.PotentialPaths, Gaps: flow.Gaps,
			ScannedNodes: flow.ScannedNodes, ScannedEdges: flow.ScannedEdges,
			Truncated: flow.Truncated, TruncationReason: flow.TruncationReason,
		}, nil
	default:
		return toolscontract.GraphQueryResult{}, fmt.Errorf("unknown graph query type: %s", req.QueryType)
	}
}

func boundedDepth(requested, maximum int) int {
	if maximum <= 0 || (requested > 0 && requested <= maximum) {
		return requested
	}
	return maximum
}

func graphQueryCallResult(queryType string, result toolscontract.CallQueryResult) toolscontract.GraphQueryResult {
	return toolscontract.GraphQueryResult{
		QueryType: queryType, Node: &result.Root, Nodes: result.Nodes, Edges: result.Edges,
		Boundaries:   result.Boundaries,
		ScannedNodes: result.ScannedNodes, ScannedEdges: result.ScannedEdges,
		Truncated: result.Truncated, TruncationReason: result.TruncationReason,
	}
}
