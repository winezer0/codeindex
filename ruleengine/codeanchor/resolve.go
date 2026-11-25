// Package codeanchor resolves CODE matches through native scoped graph queries.
package codeanchor

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

const (
	// DefaultMaxCandidates bounds retained interpretations of one text match.
	DefaultMaxCandidates = 8
	// DefaultMaxNodes bounds catalog work for one source-range query.
	DefaultMaxNodes = 10000
	// GapScopeAmbiguous retains unresolved source-file scope identity.
	GapScopeAmbiguous = "scope_ambiguous"
	// GapCandidateTruncated reports eligible interpretations beyond the retained limit.
	GapCandidateTruncated = "candidate_truncated"
	// GapCatalogIncomplete reports lost catalog work without claiming absence.
	GapCatalogIncomplete = "anchor_catalog_incomplete"
	// GapTraversalNodeMissing separates matched text evidence from missing execution ownership.
	GapTraversalNodeMissing = "traversal_node_missing"

	contextRequired          = "code anchor: context is required"
	sourceRequired           = "code anchor: query source is required"
	catalogIncompleteMessage = "code anchor: file node catalog is incomplete"
)

// ErrIncompleteCatalog preserves the distinction between bounded work loss and complete absence.
var ErrIncompleteCatalog = errors.New(catalogIncompleteMessage)

// resolve ranks scoped native facts and preserves partial catalog evidence on failure.
func resolve(ctx context.Context, source Source, request ResolveRequest) (Resolution, error) {
	if ctx == nil {
		return Resolution{}, errors.New(contextRequired)
	}
	if source == nil {
		return Resolution{}, errors.New(sourceRequired)
	}
	if err := ctx.Err(); err != nil {
		return Resolution{}, err
	}
	target := normalizeRange(request.Range)
	if target.StartLine == 0 {
		return Resolution{Status: StatusCodeOnly, GapCodes: []string{StatusCodeOnly}}, nil
	}
	nodes, catalog, catalogErr := queryFileNodes(ctx, source, request)
	result := Resolution{Catalog: catalog}
	nodes = filterScope(nodes, request)
	if ambiguousScope(nodes, request) {
		result.Status, result.GapCodes = GapScopeAmbiguous, []string{GapScopeAmbiguous}
		return result, errors.Join(toolscontract.ErrAmbiguousScope, catalogErr)
	}
	ranked := rankCandidates(nodes, target, request.SourceRoot)
	result.EligibleCandidates = len(ranked)
	limit := request.MaxCandidates
	if limit <= 0 {
		limit = DefaultMaxCandidates
	}
	if len(ranked) > limit {
		ranked = ranked[:limit]
		result.GapCodes = append(result.GapCodes, GapCandidateTruncated)
	}
	result.Candidates = ranked
	if catalogErr != nil {
		result.GapCodes = append(result.GapCodes, GapCatalogIncomplete)
		return result, catalogErr
	}
	if len(ranked) > 0 {
		result.Status = StatusMatched
		return result, attachCallables(ctx, source, result.Candidates, target, request)
	}
	fallback, err := findCallable(ctx, source, target, request)
	if err != nil {
		return result, err
	}
	if fallback != nil {
		result.Candidates = []Candidate{{CallableNode: fallback, LocationSource: StatusCallableFallback}}
		result.Status = StatusCallableFallback
		return result, nil
	}
	result.Status = StatusCodeOnly
	result.GapCodes = append(result.GapCodes, StatusCodeOnly)
	return result, nil
}

// queryFileNodes uses one scoped catalog across all normalized path variants.
func queryFileNodes(ctx context.Context, source Source, request ResolveRequest) ([]*toolscontract.NodeInfo, toolscontract.CatalogPageResult, error) {
	paths := pathVariants(request.Range.FilePath, request.SourceRoot)
	if len(paths) == 0 {
		return nil, toolscontract.CatalogPageResult{}, nil
	}
	maximum := request.MaxNodes
	if maximum <= 0 {
		maximum = DefaultMaxNodes
	}
	query := toolscontract.NodeCatalogRequest{FilePaths: paths,
		CatalogScope: toolscontract.CatalogScope{WorkspaceID: request.WorkspaceID, RepoPrefix: request.RepoPrefix, ProjectID: request.ProjectID, ScopeID: request.ScopeID}}
	var nodes []*toolscontract.NodeInfo
	var catalog toolscontract.CatalogPageResult
	for {
		if err := ctx.Err(); err != nil {
			return nodes, catalog, err
		}
		query.Limit = min(toolscontract.MaxCatalogLimit, maximum-len(nodes))
		page, err := source.QueryNodes(ctx, query)
		if query.ExpectedSnapshotIdentity != "" && page.SnapshotIdentity != query.ExpectedSnapshotIdentity {
			if err != nil && page.SnapshotIdentity == "" {
				return nodes, catalog, err
			}
			return nodes, catalog, errors.Join(toolscontract.ErrRevisionMismatch, err)
		}
		catalog = page.CatalogPageResult
		remaining := maximum - len(nodes)
		count := min(len(page.Nodes), remaining)
		for _, node := range page.Nodes[:count] {
			nodes = append(nodes, &node)
		}
		if err != nil {
			return nodes, catalog, err
		}
		if count < len(page.Nodes) {
			catalog.Truncated = true
			return nodes, catalog, ErrIncompleteCatalog
		}
		if !page.Truncated {
			return nodes, catalog, nil
		}
		if len(nodes) >= maximum || page.NextOffset <= query.Offset || len(page.Nodes) == 0 || page.SnapshotIdentity == "" {
			return nodes, catalog, ErrIncompleteCatalog
		}
		query.Offset, query.ExpectedSnapshotIdentity = page.NextOffset, page.SnapshotIdentity
	}
}

// attachCallables preserves precise evidence nodes while resolving execution ownership once.
func attachCallables(ctx context.Context, source Source, candidates []Candidate, target SourceRange, request ResolveRequest) error {
	var callable *toolscontract.NodeInfo
	resolved := false
	for index := range candidates {
		matched := candidates[index].MatchedNode
		if matched != nil && basetypes.IsCallableNodeKind(matched.Kind) {
			continue
		}
		if !resolved {
			var err error
			callable, err = findCallable(ctx, source, target, request)
			if err != nil {
				return err
			}
			resolved = true
		}
		candidates[index].CallableNode = callable
	}
	return nil
}

// findCallable applies the same complete scope when catalog candidates need ownership.
func findCallable(ctx context.Context, source Source, target SourceRange, request ResolveRequest) (*toolscontract.NodeInfo, error) {
	for _, path := range pathVariants(target.FilePath, request.SourceRoot) {
		result, err := source.FindEnclosingCallableByRange(ctx, toolscontract.EnclosingCallableRangeRequest{
			FilePath: path, StartLine: target.StartLine, EndLine: target.EndLine,
			WorkspaceID: request.WorkspaceID, RepoPrefix: request.RepoPrefix, ProjectID: request.ProjectID, ScopeID: request.ScopeID})
		if err == nil {
			if result.Callable.ID != "" && len(filterScope([]*toolscontract.NodeInfo{&result.Callable}, request)) > 0 {
				return &result.Callable, nil
			}
			continue
		}
		if !errors.Is(err, toolscontract.ErrNodeNotFound) {
			return nil, err
		}
	}
	return nil, nil
}
