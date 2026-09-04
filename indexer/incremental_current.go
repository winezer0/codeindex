package indexer

import (
	"context"
	"fmt"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/codeindex/precontext/importconfig"
	"github.com/winezer0/codeindex/scope"
)

// PrepareIncrementalContext loads the current repository precontext for an
// indexer that was opened from an existing graph database.
func (idx *Indexer) PrepareIncrementalContext(absRoot string) error {
	return idx.PrepareIncrementalContextContext(context.Background(), absRoot)
}

// PrepareIncrementalContextContext loads pre-context while honoring cancellation.
func (idx *Indexer) PrepareIncrementalContextContext(ctx context.Context, absRoot string) error {
	if idx == nil || idx.graph == nil {
		return fmt.Errorf("incremental indexer is not initialized")
	}
	exclusionSpec := idx.config.ExclusionSpec()
	layout := precontext.ScanLayoutContext(ctx, precontext.ScanInput{
		RootPath:    absRoot,
		RepoPrefix:  idx.repoPrefix,
		WorkspaceID: idx.workspaceID,
		Exclusions:  &exclusionSpec,
	})
	if len(layout.Errors) > 0 {
		return fmt.Errorf("scan incremental precontext: %v", layout.Errors)
	}
	if len(layout.Repos) != 1 {
		return fmt.Errorf("incremental update requires exactly one repository, found %d", len(layout.Repos))
	}
	pc := layout.Repos[0]
	if err := validateParserPrecontext(pc); err != nil {
		return err
	}
	imports, err := importconfig.Load(pc.Repo.RootPath)
	if err != nil {
		return fmt.Errorf("load incremental import names: %w", err)
	}
	idx.prectx = pc
	idx.rootPath = pc.Repo.RootPath
	idx.repoPrefix = pc.Repo.RepoPrefix
	idx.workspaceID = pc.Repo.WorkspaceID
	idx.config.RepoPrefix = idx.repoPrefix
	idx.config.WorkspaceID = idx.workspaceID
	idx.importNames = imports
	return nil
}

// ReindexCurrentFilesContext updates only files whose persisted modification
// time differs from the current repository snapshot, including deleted files.
func (idx *Indexer) ReindexCurrentFilesContext(ctx context.Context, absRoot string) (*IndexResult, error) {
	if ctx == nil {
		return nil, graph_store.ErrNilContext
	}
	if err := idx.PrepareIncrementalContextContext(ctx, absRoot); err != nil {
		return nil, err
	}
	reader, ok := idx.graph.(graph_store.ContextFileMtimeReader)
	if !ok {
		return nil, fmt.Errorf("incremental update requires persisted file mtimes")
	}
	scopeID, err := scope.BuildScopeID(idx.workspaceID, idx.repoPrefix, ".")
	if err != nil {
		return nil, fmt.Errorf("build incremental freshness scope: %w", err)
	}
	stored, err := reader.FileMtimesContext(ctx, scopeID)
	if err != nil {
		return nil, fmt.Errorf("read incremental file mtimes: %w", err)
	}
	walked, err := idx.walkRepoContext(ctx, idx.rootPath)
	if err != nil {
		return nil, fmt.Errorf("walk incremental repository: %w", err)
	}
	current := make(map[string]int64, len(walked.files))
	for _, file := range walked.files {
		rel, err := scope.RepositoryFilePath(idx.rootPath, file.path)
		if err != nil {
			return nil, fmt.Errorf("normalize incremental file path: %w", err)
		}
		current[rel] = file.mtimeNano
	}
	changed := make(map[string]struct{})
	for file, mtime := range current {
		if stored[file] != mtime {
			changed[file] = struct{}{}
		}
	}
	for file := range stored {
		if _, exists := current[file]; !exists {
			changed[file] = struct{}{}
		}
	}
	paths := make([]string, 0, len(changed))
	for file := range changed {
		paths = append(paths, file)
	}
	sort.Strings(paths)
	return idx.ReindexFilesContext(ctx, idx.rootPath, paths)
}
