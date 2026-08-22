package indexer

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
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
	paths, err := normalizeInvalidationPaths(absRoot, files)
	if err != nil {
		return InvalidationResult{}, err
	}
	if len(paths) == 0 {
		return InvalidationResult{}, nil
	}

	result := InvalidationResult{Files: append([]string(nil), paths...)}
	scopes, err := invalidationScopesForPaths(idx, paths)
	if err != nil {
		return result, err
	}
	writer, ok := idx.graph.(graph_store.FileInvalidationWriter)
	if !ok {
		return result, fmt.Errorf("incremental invalidation requires atomic file invalidation support")
	}
	for _, group := range scopes {
		nodes, edges, err := writer.InvalidateFilesContext(ctx, group.scope, group.files)
		if err != nil {
			return result, fmt.Errorf("invalidate files in project %s: %w", group.scope.ProjectID, err)
		}
		result.NodesRemoved += nodes
		result.EdgesRemoved += edges
	}
	return result, nil
}

type invalidationScopeGroup struct {
	scope scope.CodeScope
	files []string
}

func invalidationScopesForPaths(idx *Indexer, paths []string) ([]invalidationScopeGroup, error) {
	groups := make(map[string]*invalidationScopeGroup)
	for _, file := range paths {
		value, err := scopeForIndexerPath(idx, file)
		if err != nil {
			return nil, err
		}
		group := groups[value.ScopeID]
		if group == nil {
			group = &invalidationScopeGroup{scope: value}
			groups[value.ScopeID] = group
		}
		group.files = append(group.files, file)
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := make([]invalidationScopeGroup, 0, len(keys))
	for _, key := range keys {
		result = append(result, *groups[key])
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

func normalizeInvalidationPaths(root string, files []string) ([]string, error) {
	seen := make(map[string]struct{}, len(files))
	paths := make([]string, 0, len(files))
	for _, file := range files {
		if file == "" {
			continue
		}
		path := file
		if filepath.IsAbs(path) {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return nil, fmt.Errorf("relative invalidation path %q: %w", file, err)
			}
			path = rel
		}
		path, err := scope.NormalizeRepositoryPath(path)
		if err != nil {
			return nil, fmt.Errorf("normalize invalidation path %q: %w", file, err)
		}
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths, nil
}
