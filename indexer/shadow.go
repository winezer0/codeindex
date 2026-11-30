package indexer

import (
	"context"
	"fmt"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/internal/shadow"
	"github.com/winezer0/codeindex/indexer/internal/sourcewalk"
	"github.com/winezer0/codeindex/internal/logging"
)

// shadowSwapResult is the indexer-owned lifecycle handle for a shadow graph transaction.
type shadowSwapResult struct {
	active            bool
	shadow            *graph_memory.Graph
	disk              graph_store.ContextGraphWriter
	shadowLoader      graph_store.ShadowLoadCapable
	scopedLoader      graph_store.ScopedShadowLoadCapable
	metadataWriter    graph_store.ScopedShadowMetadataWriter
	sidecars          *graph_store.SidecarSnapshot
	metadataCommitted bool
}

// shadowManager builds the internal shadow service from the current indexer context.
func (idx *Indexer) shadowManager() *shadow.Manager {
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
		BuildMetadata:          idx.buildIndexMetadata,
	}
}

func (idx *Indexer) maybeShadowSwap(ctx context.Context, fileCount int) (shadowSwapResult, error) {
	if idx == nil || idx.prectx == nil {
		return shadowSwapResult{}, fmt.Errorf("shadow swap precontext is unavailable")
	}
	service := idx.shadowManager()
	result, err := service.Swap(ctx, fileCount)
	if err != nil {
		return shadowSwapResult{}, err
	}
	converted := shadowSwapResult{
		active: result.Active, shadow: result.Shadow, disk: result.Disk,
		shadowLoader: result.ShadowLoader, scopedLoader: result.ScopedLoader,
		metadataWriter: result.MetadataWriter, sidecars: result.Sidecars,
		metadataCommitted: result.MetadataCommitted,
	}
	if converted.active {
		idx.graph = converted.shadow
		if idx.resolver != nil {
			idx.resolver.SetGraph(converted.shadow)
		}
	}
	return converted, nil
}

func (idx *Indexer) restoreShadow(res shadowSwapResult) {
	if !res.active {
		return
	}
	idx.graph = res.disk
	if idx.resolver != nil {
		idx.resolver.SetGraph(res.disk)
	}
}

func (idx *Indexer) drainShadow(ctx context.Context, res *shadowSwapResult, metadataFiles ...[]sourcewalk.WalkedFile) error {
	if res == nil || !res.active {
		return nil
	}
	service := idx.shadowManager()
	internalResult := &shadow.SwapResult{
		Active: res.active, Shadow: res.shadow, Disk: res.disk,
		ShadowLoader: res.shadowLoader, ScopedLoader: res.scopedLoader,
		MetadataWriter: res.metadataWriter, Sidecars: res.sidecars,
		MetadataCommitted: res.metadataCommitted,
	}
	if err := service.Drain(ctx, internalResult, metadataFiles...); err != nil {
		return err
	}
	res.metadataCommitted = internalResult.MetadataCommitted
	res.sidecars = internalResult.Sidecars
	idx.graph = res.disk
	if idx.resolver != nil {
		idx.resolver.SetGraph(res.disk)
	}
	return nil
}
