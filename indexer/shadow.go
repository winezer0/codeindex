package indexer

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/internal/shadow"
	"github.com/winezer0/codeindex/indexer/internal/sourcewalk"
	"github.com/winezer0/codeindex/internal/logging"
)

// shadowManager builds the internal shadow service from the current indexer context.
func (idx *Indexer) shadowManager(results ...*IndexResult) *shadow.Manager {
	var result *IndexResult
	if len(results) > 0 {
		result = results[0]
	}
	logger := idx.logger
	if logger == nil {
		logger = logging.Nop()
	}
	repoPrefix, workspaceID := idx.repoPrefix, idx.workspaceID
	if idx.prectx != nil {
		repoPrefix = idx.prectx.Repo.RepoPrefix
		workspaceID = idx.prectx.Repo.WorkspaceID
	}
	return &shadow.Manager{
		Graph: idx.graph, IndexCount: &idx.indexCount, RepoPrefix: repoPrefix,
		WorkspaceID: workspaceID, Logger: logger,
		ContextContractRebuild: idx.contextContractRebuild,
		BuildMetadata: func(ctx context.Context, files []sourcewalk.WalkedFile, graph graph_store.ContextGraphWriter) (map[string]int64, graph_store.RepoIndexState, error) {
			return idx.buildIndexMetadata(ctx, files, result, graph)
		},
	}
}

// maybeShadowSwap installs a temporary graph while preserving the shared lifecycle result.
func (idx *Indexer) maybeShadowSwap(ctx context.Context, fileCount int) (shadow.SwapResult, error) {
	if idx == nil || idx.prectx == nil {
		return shadow.SwapResult{}, fmt.Errorf("shadow swap precontext is unavailable")
	}
	service := idx.shadowManager(nil)
	result, err := service.Swap(ctx, fileCount)
	if err != nil {
		return shadow.SwapResult{}, err
	}
	if result.Active {
		idx.graph = result.Shadow
		if idx.resolver != nil {
			idx.resolver.SetGraph(result.Shadow)
		}
	}
	return result, nil
}

// restoreShadow returns the graph and resolver to the original disk store.
func (idx *Indexer) restoreShadow(res shadow.SwapResult) {
	if !res.Active {
		return
	}
	idx.graph = res.Disk
	if idx.resolver != nil {
		idx.resolver.SetGraph(res.Disk)
	}
}

// drainShadow publishes prepared facts and restores the indexer's graph ownership.
func (idx *Indexer) drainShadow(ctx context.Context, res *shadow.SwapResult, files []sourcewalk.WalkedFile, results ...*IndexResult) error {
	if res == nil || !res.Active {
		return nil
	}
	if err := idx.shadowManager(results...).Drain(ctx, res, files); err != nil {
		return err
	}
	idx.restoreShadow(*res)
	return nil
}
