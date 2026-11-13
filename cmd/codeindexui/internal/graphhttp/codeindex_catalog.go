package graphhttp

import (
	"context"
	"fmt"
	"net/http"

	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
)

// requestCatalogScope maps HTTP scope filters into the shared CodeIndex catalog contract.
func requestCatalogScope(r *http.Request) toolscontract.CatalogScope {
	scope := httpapi.Scope(r)
	return toolscontract.CatalogScope{WorkspaceID: scope.WorkspaceID, RepoPrefix: scope.RepoPrefix,
		ProjectID: scope.ProjectID, ScopeID: scope.ScopeID, Packages: httpapi.Split(r, "package")}
}

// collectCodeIndexNodes reads bounded pages on the caller's existing lease.
// A positive maximum bounds the complete result; zero retains the caller's context-bounded complete scan.
func collectCodeIndexNodes(ctx context.Context, service *codequery.Service, request toolscontract.NodeCatalogRequest, maximum int) ([]toolscontract.NodeInfo, bool, error) {
	nodes := make([]toolscontract.NodeInfo, 0)
	for {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		request.Limit = toolscontract.MaxCatalogLimit
		if maximum > 0 {
			request.Limit = min(request.Limit, maximum-len(nodes))
		}
		page, err := service.QueryNodes(ctx, request)
		if err != nil {
			return nil, false, err
		}
		nodes = append(nodes, page.Nodes...)
		if !page.Truncated {
			return nodes, false, nil
		}
		if maximum > 0 && len(nodes) >= maximum {
			return nodes, true, nil
		}
		if page.NextOffset <= request.Offset || page.SnapshotIdentity == "" {
			return nil, false, fmt.Errorf("node catalog continuation did not advance: %w", toolscontract.ErrRevisionMismatch)
		}
		request.Offset, request.ExpectedSnapshotIdentity = page.NextOffset, page.SnapshotIdentity
	}
}

// collectCodeIndexEdges reads public relation pages on the existing project lease.
func collectCodeIndexEdges(ctx context.Context, service *codequery.Service, request toolscontract.EdgeCatalogRequest) ([]toolscontract.EdgeInfo, error) {
	edges, _, err := collectCodeIndexEdgeSample(ctx, service, request, 0)
	return edges, err
}

// collectCodeIndexEdgeSample preserves continuation loss for explicitly bounded display samples.
func collectCodeIndexEdgeSample(ctx context.Context, service *codequery.Service, request toolscontract.EdgeCatalogRequest, maximum int) ([]toolscontract.EdgeInfo, bool, error) {
	var edges []toolscontract.EdgeInfo
	for {
		request.Limit = toolscontract.MaxCatalogLimit
		if maximum > 0 {
			request.Limit = min(request.Limit, maximum-len(edges))
		}
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		page, err := service.QueryEdges(ctx, request)
		if err != nil {
			return nil, false, err
		}
		edges = append(edges, page.Edges...)
		if !page.Truncated {
			return edges, false, nil
		}
		if maximum > 0 && len(edges) >= maximum {
			return edges, true, nil
		}
		if page.NextOffset <= request.Offset || page.SnapshotIdentity == "" {
			return nil, false, fmt.Errorf("edge catalog continuation did not advance: %w", toolscontract.ErrRevisionMismatch)
		}
		request.Offset, request.ExpectedSnapshotIdentity = page.NextOffset, page.SnapshotIdentity
	}
}
