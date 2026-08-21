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

	codeScope, err := scopeForIndexer(idx)
	if err != nil {
		return InvalidationResult{}, err
	}
	result := InvalidationResult{Files: append([]string(nil), paths...)}
	cleaner, _ := idx.graph.(graph_store.ScopedImportBindingCleaner)
	for _, file := range paths {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		nodes, edges, err := idx.graph.EvictFileContext(ctx, file)
		if err != nil {
			return result, fmt.Errorf("invalidate %s: %w", file, err)
		}
		result.NodesRemoved += nodes
		result.EdgesRemoved += edges
		if cleaner != nil {
			if err := cleaner.DeleteImportBindingsInScopeContext(ctx, codeScope, file); err != nil {
				return result, fmt.Errorf("invalidate import bindings %s: %w", file, err)
			}
		}
	}

	if invalidator, ok := idx.graph.(graph_store.ContextFileMtimeInvalidator); ok {
		if err := invalidator.DeleteFileMtimesContext(ctx, codeScope.ScopeID, paths); err != nil {
			return result, fmt.Errorf("invalidate file freshness: %w", err)
		}
	}
	if invalidator, ok := idx.graph.(graph_store.RepoIndexStateInvalidator); ok {
		if err := invalidator.InvalidateRepoIndexStateContext(ctx, codeScope.ScopeID); err != nil {
			return result, fmt.Errorf("invalidate repository freshness: %w", err)
		}
	}
	return result, nil
}

func scopeForIndexer(idx *Indexer) (scope.CodeScope, error) {
	if idx == nil || idx.prectx == nil {
		return scope.CodeScope{}, fmt.Errorf("incremental invalidation precontext is unavailable")
	}
	workspaceID := idx.prectx.Repo.WorkspaceID
	repoPrefix := idx.prectx.Repo.RepoPrefix
	scopeID, err := scope.BuildScopeID(workspaceID, repoPrefix, ".")
	if err != nil {
		return scope.CodeScope{}, fmt.Errorf("build incremental scope: %w", err)
	}
	return scope.CodeScope{WorkspaceID: workspaceID, RepoPrefix: repoPrefix, ProjectID: ".", ScopeID: scopeID}, nil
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
