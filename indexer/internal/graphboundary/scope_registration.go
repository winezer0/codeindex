package graphboundary

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
)

// RegisterScopes registers every project scope before enrichment and
// resolution can synthesize nodes that do not yet exist in the graph.
func RegisterScopes(ctx context.Context, graph graph_store.ContextGraphWriter, workspaceID, repoPrefix string, projectIDs []string) error {
	registry, ok := graph.(graph_store.ScopeRegistry)
	if !ok {
		return nil
	}
	if len(projectIDs) == 0 {
		projectIDs = []string{"."}
	}
	for _, projectID := range projectIDs {
		if projectID == "" {
			projectID = "."
		}
		scopeID, err := scope.BuildScopeID(workspaceID, repoPrefix, projectID)
		if err != nil {
			return fmt.Errorf("build project scope %q: %w", projectID, err)
		}
		if err := registry.RegisterScopeContext(ctx, scope.CodeScope{
			ScopeID: scopeID, WorkspaceID: workspaceID,
			RepoPrefix: repoPrefix, ProjectID: projectID,
		}); err != nil {
			return fmt.Errorf("register project scope %q: %w", projectID, err)
		}
	}
	return nil
}
