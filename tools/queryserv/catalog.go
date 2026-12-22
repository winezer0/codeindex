package queryserv

import (
	"context"
	"fmt"
	"slices"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/tools/queryprojection"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

const catalogInvalidKind = "%w: unsupported kind %q"

// QueryNodes pushes structured filtering and pagination into the leased backend.
func (s *Service) QueryNodes(ctx context.Context, request toolscontract.NodeCatalogRequest) (toolscontract.NodeCatalogResult, error) {
	// Identity pages are immutable typed graph facts shared by native rule selectors.
	// Full metadata/source projections keep their existing direct-read contract.
	if !request.IdentityOnly {
		return s.queryNodes(ctx, request)
	}
	result, _, err := CachedQuery(ctx, s, toolscontract.QueryNodesName, request, func() (toolscontract.NodeCatalogResult, error) {
		return s.queryNodes(ctx, request)
	})
	return result, err
}

// queryNodes returns one complete page, including its pinned identity and continuation receipt.
func (s *Service) queryNodes(ctx context.Context, request toolscontract.NodeCatalogRequest) (toolscontract.NodeCatalogResult, error) {
	identity, err := s.querySnapshotIdentity(ctx, request.ExpectedSnapshotIdentity)
	if err != nil {
		return toolscontract.NodeCatalogResult{}, err
	}
	reader, ok := s.store.(graph_store.ContextNodeQueryReader)
	if !ok {
		return toolscontract.NodeCatalogResult{}, toolscontract.ErrCapabilityUnavailable
	}
	page := normalizedCatalogPage(request.CatalogPage)
	kinds := make([]string, 0, len(request.Kinds))
	for _, kind := range request.Kinds {
		if !basetypes.ValidNodeKind(kind) {
			return toolscontract.NodeCatalogResult{}, fmt.Errorf(catalogInvalidKind, toolscontract.ErrInvalidCatalogQuery, kind)
		}
		kinds = append(kinds, string(kind))
	}
	nodes, err := reader.QueryNodesContext(ctx, graph_store.NodeQuery{
		IdentityOnly: request.IdentityOnly,
		Text:         request.Text, Kinds: kinds, Languages: request.Languages, Packages: request.Packages,
		WorkspaceIDs: optionalFilter(request.WorkspaceID), RepoPrefixes: optionalFilter(request.RepoPrefix),
		ProjectIDs: optionalFilter(request.ProjectID), ScopeIDs: optionalFilter(request.ScopeID),
		FilePaths: request.FilePaths, UnitIDs: request.UnitIDs, Limit: page.Limit + 1, Offset: page.Offset,
	})
	if err != nil {
		return toolscontract.NodeCatalogResult{}, err
	}
	metadata := catalogPageResult(identity, page, len(nodes))
	if metadata.Truncated {
		nodes = nodes[:page.Limit]
	}
	result := toolscontract.NodeCatalogResult{CatalogPageResult: metadata, Nodes: make([]toolscontract.NodeInfo, 0, len(nodes))}
	for _, node := range nodes {
		if request.IdentityOnly {
			node = graph_store.CatalogNodeIdentity(node)
		}
		result.Nodes = append(result.Nodes, queryprojection.EvidenceNodeInfoFromNode(node))
	}
	return result, ctx.Err()
}

// GetNodes resolves exact graph IDs under the same snapshot as every flow query.
func (s *Service) GetNodes(ctx context.Context, request toolscontract.NodeBatchRequest) (toolscontract.NodeBatchResult, error) {
	identity, err := s.querySnapshotIdentity(ctx, request.ExpectedSnapshotIdentity)
	if err != nil {
		return toolscontract.NodeBatchResult{}, err
	}
	ids := make([]string, 0, len(request.IDs))
	seen := make(map[string]bool, len(request.IDs))
	for _, id := range request.IDs {
		if id != "" && !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	found, err := s.store.GetNodesByIDsContext(ctx, ids)
	if err != nil {
		return toolscontract.NodeBatchResult{}, err
	}
	result := toolscontract.NodeBatchResult{SnapshotIdentity: identity, Nodes: make([]toolscontract.NodeInfo, 0, len(ids))}
	for _, id := range ids {
		if node := found[id]; nodeMatchesScopeFilter(node, request.Scope) {
			result.Nodes = append(result.Nodes, queryprojection.EvidenceNodeInfoFromNode(node))
		} else {
			result.MissingIDs = append(result.MissingIDs, id)
		}
	}
	return result, ctx.Err()
}

// QueryEdges reads snapshot relations without running a second graph traversal.
func (s *Service) QueryEdges(ctx context.Context, request toolscontract.EdgeCatalogRequest) (toolscontract.EdgeCatalogResult, error) {
	identity, err := s.querySnapshotIdentity(ctx, request.ExpectedSnapshotIdentity)
	if err != nil {
		return toolscontract.EdgeCatalogResult{}, err
	}
	reader, ok := s.store.(graph_store.ContextEdgeQueryReader)
	if !ok {
		return toolscontract.EdgeCatalogResult{}, toolscontract.ErrCapabilityUnavailable
	}
	page := normalizedCatalogPage(request.CatalogPage)
	for _, kind := range request.Kinds {
		if !slices.Contains(basetypes.KnownEdgeKinds(), kind) {
			return toolscontract.EdgeCatalogResult{}, fmt.Errorf(catalogInvalidKind, toolscontract.ErrInvalidCatalogQuery, kind)
		}
	}
	edges, err := reader.QueryEdgesContext(ctx, graph_store.EdgeQuery{
		Text: request.Text, Kinds: request.Kinds, FromIDs: slices.Clone(request.FromIDs), ToIDs: slices.Clone(request.ToIDs), Packages: request.Packages,
		WorkspaceIDs: optionalFilter(request.WorkspaceID), RepoPrefixes: optionalFilter(request.RepoPrefix),
		ProjectIDs: optionalFilter(request.ProjectID), ScopeIDs: optionalFilter(request.ScopeID), Limit: page.Limit + 1, Offset: page.Offset,
	})
	if err != nil {
		return toolscontract.EdgeCatalogResult{}, err
	}
	metadata := catalogPageResult(identity, page, len(edges))
	if metadata.Truncated {
		edges = edges[:page.Limit]
	}
	result := toolscontract.EdgeCatalogResult{CatalogPageResult: metadata, Edges: make([]toolscontract.EdgeInfo, 0, len(edges))}
	for _, edge := range edges {
		result.Edges = append(result.Edges, edgeInfo(edge))
	}
	return result, ctx.Err()
}

// normalizedCatalogPage applies one public page budget for nodes and relations.
func normalizedCatalogPage(page toolscontract.CatalogPage) toolscontract.CatalogPage {
	if page.Limit <= 0 {
		page.Limit = toolscontract.DefaultCatalogLimit
	}
	page.Limit = min(page.Limit, toolscontract.MaxCatalogLimit)
	page.Offset = max(page.Offset, 0)
	return page
}

// catalogPageResult exposes lookahead without returning an extra evidence item.
func catalogPageResult(identity string, page toolscontract.CatalogPage, count int) toolscontract.CatalogPageResult {
	result := toolscontract.CatalogPageResult{SnapshotIdentity: identity, Truncated: count > page.Limit}
	if result.Truncated {
		result.NextOffset = page.Offset + page.Limit
	}
	return result
}
