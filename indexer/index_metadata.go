package indexer

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/internal/sourcewalk"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/codeindex/precontext/moduleindex"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// buildIndexMetadata prepares the complete file-time ledger and repository
// freshness state for a graph snapshot.
func (idx *Indexer) buildIndexMetadata(ctx context.Context, files []sourcewalk.WalkedFile, result *IndexResult, graph graph_store.ContextGraphWriter) (map[string]int64, graph_store.RepoIndexState, error) {
	manifests, err := rustCargoManifestFiles(idx.rootPath, idx.prectx)
	if err != nil {
		return nil, graph_store.RepoIndexState{}, fmt.Errorf("read Cargo manifest metadata: %w", err)
	}
	mtimes := make(map[string]int64, len(files)+len(manifests))
	for _, file := range files {
		rel, err := scope.RepositoryFilePath(idx.rootPath, file.Path)
		if err != nil {
			return nil, graph_store.RepoIndexState{}, fmt.Errorf("index metadata relative path: %w", err)
		}
		mtimes[rel] = file.MtimeNano
	}
	for _, file := range manifests {
		rel, err := scope.RepositoryFilePath(idx.rootPath, file.Path)
		if err != nil {
			return nil, graph_store.RepoIndexState{}, fmt.Errorf("index metadata Cargo manifest path: %w", err)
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
	contractSnapshot, err := analysiscontract.SystemEnvironmentSnapshot(analysiscontract.ContractSnapshotWithDataflowCapabilitiesAndStatus(
		idx.config.EnableStdlibCallableFallback, idx.config.ParserOptions.StageEnabled(pipeline.StageBaseValueFlow), idx.config.ParserOptions.StageEnabled(pipeline.StageFullValueFlow), fullValueFlowCompletionStatus(result, idx.config.ParserOptions.StageEnabled(pipeline.StageFullValueFlow))), idx.config.SystemEnvironments)
	if err != nil {
		return nil, graph_store.RepoIndexState{}, fmt.Errorf("build system environment contract: %w", err)
	}
	return mtimes, graph_store.RepoIndexState{
		ScopeID:                  scopeID,
		WorkspaceID:              idx.prectx.Repo.WorkspaceID,
		RepoPrefix:               idx.repoPrefix,
		ProjectID:                ".",
		IndexedAt:                time.Now().UTC().Unix(),
		NodeCount:                stats.TotalNodes,
		EdgeCount:                stats.TotalEdges,
		AnalysisContractSnapshot: contractSnapshot,
	}, nil
}

func rustCargoManifestFiles(root string, pc *precontext.Context) ([]sourcewalk.WalkedFile, error) {
	if pc == nil || pc.ModuleIndex == nil || pc.ProjectIndex == nil {
		return nil, nil
	}
	files := make([]sourcewalk.WalkedFile, 0)
	seen := make(map[string]struct{})
	for _, project := range pc.ProjectIndex.Projects() {
		for _, module := range pc.ModuleIndex.ModulesForProject(project.ID) {
			if module.Ecosystem != moduleindex.EcosystemCargo || module.ManifestPath == "" {
				continue
			}
			manifestPath := filepath.Join(module.Root, module.ManifestPath)
			info, err := os.Stat(manifestPath)
			if err != nil {
				return nil, fmt.Errorf("stat %s: %w", manifestPath, err)
			}
			rel, err := scope.RepositoryFilePath(root, manifestPath)
			if err != nil {
				return nil, fmt.Errorf("normalize %s: %w", manifestPath, err)
			}
			if _, exists := seen[rel]; exists {
				continue
			}
			seen[rel] = struct{}{}
			files = append(files, sourcewalk.WalkedFile{
				Path: manifestPath, Language: "toml", Size: info.Size(), MtimeNano: info.ModTime().UnixNano(),
			})
		}
	}
	return files, nil
}

// persistIndexMetadata stores the completed index's stable graph counts and file-time ledger.
func (idx *Indexer) persistIndexMetadata(ctx context.Context, files []sourcewalk.WalkedFile, result *IndexResult) error {
	mtimes, state, err := idx.buildIndexMetadata(ctx, files, result, idx.graph)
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

func fullValueFlowCompletionStatus(result *IndexResult, enabled bool) string {
	if !enabled {
		return analysiscontract.FullValueFlowStatusDisabled
	}
	if result == nil || result.SkippedFiles > 0 || len(result.FailedFiles) > 0 {
		return analysiscontract.FullValueFlowStatusPartial
	}
	statuses := result.Quality.StageStatuses[basetypes.StageFullValueFlow]
	if statuses[basetypes.StageStatusSuccess] == 0 ||
		statuses[basetypes.StageStatusPartial] > 0 ||
		statuses[basetypes.StageStatusFailed] > 0 ||
		statuses[basetypes.StageStatusSkipped] > 0 ||
		statuses[basetypes.StageStatusUnsupported] > 0 {
		return analysiscontract.FullValueFlowStatusPartial
	}
	return analysiscontract.FullValueFlowStatusComplete
}
