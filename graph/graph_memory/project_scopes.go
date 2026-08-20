package graph_memory

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
)

// ListProjectScopesContext returns deterministic project scopes from memory.
func (g *Graph) ListProjectScopesContext(ctx context.Context) ([]graph_store.ProjectScope, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	type key struct {
		scopeID, workspaceID, repositoryID, repoPrefix, projectID, language string
	}
	counts := make(map[key]int)
	for _, node := range g.allNodes() {
		if node == nil {
			continue
		}
		counts[key{node.ScopeID, node.WorkspaceID, node.RepositoryID, node.RepoPrefix, node.ProjectID, node.Language}]++
	}
	result := make([]graph_store.ProjectScope, 0, len(counts))
	for k, count := range counts {
		result = append(result, graph_store.ProjectScope{ScopeID: k.scopeID, WorkspaceID: k.workspaceID, RepositoryID: k.repositoryID, RepoPrefix: k.repoPrefix, ProjectID: k.projectID, Language: k.language, NodeCount: count})
	}
	sort.Slice(result, func(i, j int) bool {
		left, right := result[i], result[j]
		if left.WorkspaceID != right.WorkspaceID {
			return left.WorkspaceID < right.WorkspaceID
		}
		if left.RepoPrefix != right.RepoPrefix {
			return left.RepoPrefix < right.RepoPrefix
		}
		if left.RepositoryID != right.RepositoryID {
			return left.RepositoryID < right.RepositoryID
		}
		if left.ProjectID != right.ProjectID {
			return left.ProjectID < right.ProjectID
		}
		return left.Language < right.Language
	})
	return result, ctx.Err()
}
