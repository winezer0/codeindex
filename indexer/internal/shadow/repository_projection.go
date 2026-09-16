package shadow

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
)

// RepositoryProjection copies one repository view from a shared shadow graph.
func RepositoryProjection(ctx context.Context, source *graph_memory.Graph, workspaceID, repoPrefix string) (*graph_memory.Graph, error) {
	projection := graph_memory.New()
	nodes, err := graph_store.ReadAllNodesStrict(ctx, source)
	if err != nil {
		return nil, err
	}
	edges, err := graph_store.ReadAllEdgesStrict(ctx, source)
	if err != nil {
		return nil, err
	}
	ids := make(map[string]struct{})
	for _, node := range nodes {
		if node == nil || node.WorkspaceID != workspaceID || node.RepoPrefix != repoPrefix {
			continue
		}
		ids[node.ID] = struct{}{}
		if err := projection.AddNodeContext(ctx, graph_store.CloneNode(node)); err != nil {
			return nil, err
		}
	}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		if _, from := ids[edge.From]; !from {
			if _, to := ids[edge.To]; !to {
				continue
			}
		}
		if err := projection.AddEdgeContext(ctx, graph_store.CloneEdge(edge)); err != nil {
			return nil, err
		}
	}
	scopes, err := source.ListScopesContext(ctx, scope.ScopeFilter{WorkspaceID: workspaceID, RepoPrefix: repoPrefix})
	if err != nil {
		return nil, err
	}
	for _, codeScope := range scopes {
		if err := projection.RegisterScopeContext(ctx, codeScope); err != nil {
			return nil, err
		}
		bindings, err := source.ListAllImportBindingsInScopeContext(ctx, codeScope)
		if err != nil {
			return nil, err
		}
		for _, binding := range bindings {
			if err := projection.UpsertImportBindingsInScopeContext(ctx, []graph_store.ImportBinding{binding}); err != nil {
				return nil, err
			}
		}
	}
	return projection, nil
}
