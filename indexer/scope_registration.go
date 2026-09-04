package indexer

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
)

// registerPrecontextScopes registers every project scope before enrichment and
// resolution can synthesize nodes that do not yet exist in the graph.
func (idx *Indexer) registerPrecontextScopes(ctx context.Context) error {
	if idx == nil || idx.prectx == nil {
		return fmt.Errorf("indexer precontext is unavailable")
	}
	registry, ok := idx.graph.(graph_store.ScopeRegistry)
	if !ok {
		return nil
	}
	projectIDs := []string{"."}
	if idx.prectx.ProjectIndex != nil {
		projectIDs = projectIDs[:0]
		for _, project := range idx.prectx.ProjectIndex.Projects() {
			projectID := project.ID
			if projectID == "" {
				projectID = "."
			}
			projectIDs = append(projectIDs, projectID)
		}
		if len(projectIDs) == 0 {
			projectIDs = append(projectIDs, ".")
		}
	}
	for _, projectID := range projectIDs {
		if projectID == "" {
			projectID = "."
		}
		scopeID, err := scope.BuildScopeID(idx.prectx.Repo.WorkspaceID, idx.prectx.Repo.RepoPrefix, projectID)
		if err != nil {
			return fmt.Errorf("build project scope %q: %w", projectID, err)
		}
		if err := registry.RegisterScopeContext(ctx, scope.CodeScope{
			ScopeID: scopeID, WorkspaceID: idx.prectx.Repo.WorkspaceID,
			RepoPrefix: idx.prectx.Repo.RepoPrefix, ProjectID: projectID,
		}); err != nil {
			return fmt.Errorf("register project scope %q: %w", projectID, err)
		}
	}
	return nil
}
