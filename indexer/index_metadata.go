package indexer

import (
	"context"
	"fmt"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/internal/sourcewalk"
	"github.com/winezer0/codeindex/scope"
)

// buildIndexMetadata prepares the complete file-time ledger and repository
// freshness state for a graph snapshot.
func (idx *Indexer) buildIndexMetadata(ctx context.Context, files []sourcewalk.WalkedFile, graph graph_store.ContextGraphWriter) (map[string]int64, graph_store.RepoIndexState, error) {
	mtimes := make(map[string]int64, len(files))
	for _, file := range files {
		rel, err := scope.RepositoryFilePath(idx.rootPath, file.Path)
		if err != nil {
			return nil, graph_store.RepoIndexState{}, fmt.Errorf("index metadata relative path: %w", err)
		}
		mtimes[rel] = file.MtimeNano
	}
	stats, err := graph_store.ReadStatsStrict(ctx, graph)
	if err != nil {
		return nil, graph_store.RepoIndexState{}, fmt.Errorf("read graph stats: %w", err)
	}
	scopeID, err := scope.BuildScopeID(idx.prectx.Repo.WorkspaceID, idx.prectx.Repo.RepoPrefix, ".")
	if err != nil {
		return nil, graph_store.RepoIndexState{}, fmt.Errorf("build index scope: %w", err)
	}
	return mtimes, graph_store.RepoIndexState{
		ScopeID:                  scopeID,
		WorkspaceID:              idx.prectx.Repo.WorkspaceID,
		RepoPrefix:               idx.repoPrefix,
		ProjectID:                ".",
		IndexedAt:                time.Now().UTC().Unix(),
		NodeCount:                stats.TotalNodes,
		EdgeCount:                stats.TotalEdges,
		AnalysisContractSnapshot: contextContractSnapshot(idx.config.EnableStdlibCallableFallback),
	}, nil
}

// persistIndexMetadata stores the completed index's stable graph counts and file-time ledger.
func (idx *Indexer) persistIndexMetadata(ctx context.Context, files []sourcewalk.WalkedFile) error {
	mtimes, state, err := idx.buildIndexMetadata(ctx, files, idx.graph)
	if err != nil {
		return err
	}
	if writer, ok := idx.graph.(graph_store.ContextFileMtimeReplacer); ok {
		if err := writer.ReplaceFileMtimesContext(ctx, state.ScopeID, mtimes); err != nil {
			return fmt.Errorf("replace file mtimes: %w", err)
		}
	}
	writer, ok := idx.graph.(graph_store.RepoIndexStateWriter)
	if !ok {
		return nil
	}
	if err := writer.SetRepoIndexStateContext(ctx, state); err != nil {
		return fmt.Errorf("set repo index state: %w", err)
	}
	return nil
}
