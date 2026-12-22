package indexer

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/internal/incremental"
	"github.com/winezer0/codeindex/indexer/internal/sourcewalk"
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
	loaded, err := idx.loadIncrementalContext(ctx, absRoot)
	if err != nil {
		return err
	}
	idx.applyIncrementalContext(loaded)
	return nil
}

type loadedIncrementalContext struct {
	precontext *precontext.Context
	imports    importconfig.Overrides
}

func (idx *Indexer) loadIncrementalContext(ctx context.Context, absRoot string) (*loadedIncrementalContext, error) {
	if idx == nil || idx.graph == nil {
		return nil, fmt.Errorf("incremental indexer is not initialized")
	}
	exclusionSpec := idx.config.ExclusionSpec()
	layout := precontext.ScanLayoutContext(ctx, precontext.ScanInput{
		RootPath:    absRoot,
		RepoPrefix:  idx.repoPrefix,
		WorkspaceID: idx.workspaceID,
		Exclusions:  &exclusionSpec,
	})
	if len(layout.Errors) > 0 {
		return nil, fmt.Errorf("scan incremental precontext: %v", layout.Errors)
	}
	if len(layout.Repos) != 1 {
		return nil, fmt.Errorf("incremental update requires exactly one repository, found %d", len(layout.Repos))
	}
	pc := layout.Repos[0]
	if err := validateParserPrecontext(pc); err != nil {
		return nil, err
	}
	imports, err := importconfig.Load(pc.Repo.RootPath)
	if err != nil {
		return nil, fmt.Errorf("load incremental import names: %w", err)
	}
	return &loadedIncrementalContext{precontext: pc, imports: imports}, nil
}

func (idx *Indexer) applyIncrementalContext(loaded *loadedIncrementalContext) {
	if idx == nil || loaded == nil || loaded.precontext == nil {
		return
	}
	idx.prectx = loaded.precontext
	idx.rootPath = loaded.precontext.Repo.RootPath
	idx.repoPrefix = loaded.precontext.Repo.RepoPrefix
	idx.workspaceID = loaded.precontext.Repo.WorkspaceID
	idx.config.RepoPrefix = idx.repoPrefix
	idx.config.WorkspaceID = idx.workspaceID
	idx.importNames = loaded.imports
}

// ReindexCurrentFilesContext updates only files whose persisted modification
// time differs from the current repository snapshot, including deleted files.
func (idx *Indexer) ReindexCurrentFilesContext(ctx context.Context, absRoot string) (*IndexResult, error) {
	if ctx == nil {
		return nil, graph_store.ErrNilContext
	}
	loaded, err := idx.loadIncrementalContext(ctx, absRoot)
	if err != nil {
		return nil, err
	}
	reader, ok := idx.graph.(graph_store.ContextFileMtimeReader)
	if !ok {
		return nil, fmt.Errorf("incremental update requires persisted file mtimes")
	}
	pc := loaded.precontext
	scopeID, err := scope.BuildScopeID(pc.Repo.WorkspaceID, pc.Repo.RepoPrefix, ".")
	if err != nil {
		return nil, fmt.Errorf("build incremental freshness scope: %w", err)
	}
	stored, err := reader.FileMtimesContext(ctx, scopeID)
	if err != nil {
		return nil, fmt.Errorf("read incremental file mtimes: %w", err)
	}
	walked, err := sourcewalk.Walk(ctx, sourcewalk.Options{
		RootPath: pc.Repo.RootPath, MaxFileSize: idx.config.MaxFileSize,
		ExclusionPolicy: pc.ExclusionPolicy, Detector: idx.transforms,
	})
	if err != nil {
		return nil, fmt.Errorf("walk incremental repository: %w", err)
	}
	manifests, err := rustCargoManifestFiles(pc.Repo.RootPath, pc)
	if err != nil {
		return nil, fmt.Errorf("read Cargo manifest freshness: %w", err)
	}
	currentFiles := append(append([]sourcewalk.WalkedFile(nil), walked.Files...), manifests...)
	paths, err := incremental.ChangedFiles(pc.Repo.RootPath, stored, currentFiles)
	if err != nil {
		return nil, fmt.Errorf("normalize incremental file path: %w", err)
	}
	if len(paths) == 0 {
		idx.applyIncrementalContext(loaded)
		return &IndexResult{RepoPrefix: idx.repoPrefix}, nil
	}
	// A reopened graph has no live precontext yet. Seed it from the same
	// snapshot used for freshness detection; initialized indexers retain the
	// old context so manifest changes can invalidate former package owners.
	if idx.prectx == nil {
		idx.applyIncrementalContext(loaded)
	}
	return idx.reindexFilesContext(ctx, pc.Repo.RootPath, paths, loaded, &walked)
}
