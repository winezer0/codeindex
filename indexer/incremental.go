package indexer

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/internal/incremental"
	"github.com/winezer0/codeindex/scope"
)

// InvalidationResult reports the graph rows removed by a file-level
// invalidation. The caller may parse the same paths afterwards and publish a
// fresh index state only after that parse and resolver pass completes.
type InvalidationResult struct {
	Files        []string
	NodesRemoved int
	EdgesRemoved int
}

// InvalidateFilesContext removes all generated graph data owned by files and
// invalidates the associated import, freshness, and query-cache state.
//
// This operation deliberately does not parse files. A caller can invalidate
// deleted and changed paths first, then parse the changed paths and run the
// normal enrichment/resolution passes. The graph projection revision advances
// through the backend mutation, which invalidates revision-keyed query caches.
func (idx *Indexer) InvalidateFilesContext(ctx context.Context, absRoot string, files []string) (InvalidationResult, error) {
	if ctx == nil {
		return InvalidationResult{}, graph_store.ErrNilContext
	}
	if idx == nil {
		return InvalidationResult{}, fmt.Errorf("indexer is nil")
	}
	if err := idx.beginIndex(); err != nil {
		return InvalidationResult{}, err
	}
	defer idx.endIndex()
	if idx.graph == nil {
		return InvalidationResult{}, fmt.Errorf("indexer graph is nil")
	}
	if idx.prectx == nil {
		return InvalidationResult{}, fmt.Errorf("incremental invalidation requires an initialized precontext")
	}
	if absRoot == "" {
		absRoot = idx.rootPath
	}
	if absRoot == "" {
		return InvalidationResult{}, fmt.Errorf("incremental invalidation root is required")
	}
	paths, err := incremental.NormalizeInvalidationPaths(absRoot, files)
	if err != nil {
		return InvalidationResult{}, err
	}
	if len(paths) == 0 {
		return InvalidationResult{}, nil
	}
	result := InvalidationResult{Files: append([]string(nil), paths...)}
	scopes, err := incremental.GroupByScope(paths, func(file string) (scope.CodeScope, error) {
		return scopeForIndexerPath(idx, file)
	})
	if err != nil {
		return result, err
	}
	writer, ok := idx.graph.(graph_store.FileInvalidationWriter)
	if !ok {
		return result, fmt.Errorf("incremental invalidation requires atomic file invalidation support")
	}
	for _, group := range scopes {
		nodes, edges, err := writer.InvalidateFilesContext(ctx, group.Scope, group.Files)
		if err != nil {
			return result, fmt.Errorf("invalidate files in project %s: %w", group.Scope.ProjectID, err)
		}
		result.NodesRemoved += nodes
		result.EdgesRemoved += edges
	}
	return result, nil
}

func scopeForIndexerPath(idx *Indexer, file string) (scope.CodeScope, error) {
	projectID := "."
	if idx != nil && idx.prectx != nil && idx.prectx.ProjectIndex != nil {
		if project, ok := idx.prectx.ProjectIndex.LookupRelPath(file); ok {
			projectID = project.ID
		}
	}
	return scopeForIndexerProject(idx, projectID)
}
func scopeForIndexerProject(idx *Indexer, projectID string) (scope.CodeScope, error) {
	if idx == nil || idx.prectx == nil {
		return scope.CodeScope{}, fmt.Errorf("incremental invalidation precontext is unavailable")
	}
	workspaceID := idx.prectx.Repo.WorkspaceID
	repoPrefix := idx.prectx.Repo.RepoPrefix
	scopeID, err := scope.BuildScopeID(workspaceID, repoPrefix, projectID)
	if err != nil {
		return scope.CodeScope{}, fmt.Errorf("build incremental scope: %w", err)
	}
	return scope.CodeScope{WorkspaceID: workspaceID, RepoPrefix: repoPrefix, ProjectID: projectID, ScopeID: scopeID}, nil
}
