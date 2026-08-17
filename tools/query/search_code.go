package query

import (
	"context"
	"fmt"
	"strings"

	grepcode "github.com/winezer0/codeindex/tools/grep_code"
	searchcode "github.com/winezer0/codeindex/tools/search_code"
)

// SearchCode performs graph-aware hybrid code search.
func (s *Service) SearchCode(ctx context.Context, req SearchCodeRequest) ([]CodeSearchHit, error) {
	return s.searchCode(ctx, req, false)
}

func (s *Service) searchCode(ctx context.Context, req SearchCodeRequest, disableTextSearch bool) ([]CodeSearchHit, error) {
	hits, err := s.codeSearcher.Search(ctx, searchcode.Request{
		Query: req.Query, Limit: req.Limit, RepoPrefix: req.RepoPrefix,
		Language: req.Language, Kinds: req.Kinds, DisableTextSearch: disableTextSearch,
	})
	if err != nil {
		if err == searchcode.ErrEmptyQuery {
			return nil, ErrEmptyQuery
		}
		return nil, err
	}
	result := make([]CodeSearchHit, 0, len(hits))
	for _, hit := range hits {
		result = append(result, CodeSearchHit{
			Node: nodeInfo(hit.Node), Score: hit.Score, MatchStages: hit.MatchStages,
			MatchedTerms: hit.MatchedTerms, InEdges: edgeInfos(hit.InEdges, defaultMaxEdges, nil),
			OutEdges: edgeInfos(hit.OutEdges, defaultMaxEdges, nil),
		})
	}
	return result, nil
}

// GrepCode performs bounded raw text search within the configured repository root.
func (s *Service) GrepCode(ctx context.Context, req GrepCodeRequest) (GrepCodeResult, error) {
	if s.grepSearcher == nil {
		return GrepCodeResult{}, ErrSearchRootRequired
	}
	result, err := s.grepSearcher.Search(ctx, grepcode.Request{
		Pattern: req.Pattern, Path: req.Path, Glob: req.Glob,
		CaseInsensitive: req.CaseInsensitive, MaxResults: req.MaxResults, AllowedPaths: req.AllowedPaths,
	})
	if err != nil {
		return GrepCodeResult{}, err
	}
	out := GrepCodeResult{Truncated: result.Truncated, Matches: make([]GrepCodeMatch, 0, len(result.Matches))}
	for _, match := range result.Matches {
		out.Matches = append(out.Matches, GrepCodeMatch{FilePath: match.FilePath, Line: match.Line, Content: match.Content})
	}
	return out, nil
}

// ReadFile reads a bounded source file through the configured file service.
func (s *Service) ReadFile(ctx context.Context, req ReadFileRequest) (ReadFileResult, error) {
	if s.fileService == nil {
		return ReadFileResult{}, ErrSearchRootRequired
	}
	return s.fileService.ReadFile(ctx, req)
}

// CodeSnippet reads a source range with surrounding context.
func (s *Service) CodeSnippet(ctx context.Context, req CodeSnippetRequest) (CodeSnippetResult, error) {
	if s.fileService == nil {
		return CodeSnippetResult{}, ErrSearchRootRequired
	}
	return s.fileService.CodeSnippet(ctx, req)
}

// ListFiles lists bounded repository entries.
func (s *Service) ListFiles(ctx context.Context, req ListFilesRequest) (ListFilesResult, error) {
	if s.fileService == nil {
		return ListFilesResult{}, ErrSearchRootRequired
	}
	return s.fileService.ListFiles(ctx, req)
}

// GlobFiles lists bounded repository entries matching a glob pattern.
func (s *Service) GlobFiles(ctx context.Context, req GlobFilesRequest) (GlobFilesResult, error) {
	if s.fileService == nil {
		return GlobFilesResult{}, ErrSearchRootRequired
	}
	return s.fileService.GlobFiles(ctx, req)
}

// GraphQuery executes one bounded symbol, call, or data-flow query.
func (s *Service) GraphQuery(ctx context.Context, req GraphQueryRequest) (GraphQueryResult, error) {
	if err := ctx.Err(); err != nil {
		return GraphQueryResult{}, err
	}
	if strings.TrimSpace(req.Symbol) == "" {
		return GraphQueryResult{}, ErrEmptyQuery
	}
	switch strings.ToLower(strings.TrimSpace(req.QueryType)) {
	case "resolve", "resolve_node":
		result, err := s.GetSymbolContext(ctx, SymbolContextRequest{Query: req.Symbol})
		if err != nil {
			return GraphQueryResult{}, err
		}
		return GraphQueryResult{QueryType: "resolve_node", Node: &result.Node}, nil
	case "find_callers":
		result, err := s.FindCallers(ctx, CallQueryRequest{Symbol: req.Symbol, Depth: req.Depth})
		if err != nil {
			return GraphQueryResult{}, err
		}
		return GraphQueryResult{QueryType: "find_callers", Node: &result.Root, Nodes: result.Nodes}, nil
	case "find_callees":
		result, err := s.FindCallees(ctx, CallQueryRequest{Symbol: req.Symbol, Depth: req.Depth})
		if err != nil {
			return GraphQueryResult{}, err
		}
		return GraphQueryResult{QueryType: "find_callees", Node: &result.Root, Nodes: result.Nodes}, nil
	case "find_taint_paths":
		if strings.TrimSpace(req.Target) == "" {
			return GraphQueryResult{}, ErrEmptyQuery
		}
		source, err := s.resolveNode(ctx, req.Symbol)
		if err != nil {
			return GraphQueryResult{}, err
		}
		target, err := s.resolveNode(ctx, req.Target)
		if err != nil {
			return GraphQueryResult{}, err
		}
		flow, err := s.FlowBetween(ctx, FlowBetweenRequest{SourceID: source.ID, SinkID: target.ID, MaxDepth: req.Depth})
		if err != nil {
			return GraphQueryResult{}, err
		}
		paths := make([]GraphPath, 0, len(flow.Paths))
		for _, path := range flow.Paths {
			paths = append(paths, GraphPath{NodeIDs: path.IDs})
		}
		return GraphQueryResult{QueryType: "find_taint_paths", Paths: paths}, nil
	default:
		return GraphQueryResult{}, fmt.Errorf("unknown graph query type: %s", req.QueryType)
	}
}
