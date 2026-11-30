package shadow

import (
	"context"
	"fmt"
	"log/slog"
	"sync/atomic"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/internal/incremental"
	"github.com/winezer0/codeindex/indexer/internal/sourcewalk"
	"github.com/winezer0/codeindex/internal/logging"
)

// Manager owns temporary graph creation, swapping, batch draining, and atomic publication.
type Manager struct {
	Graph                  graph_store.ContextGraphWriter
	IndexCount             *atomic.Int32
	RepoPrefix             string
	WorkspaceID            string
	Logger                 *slog.Logger
	ContextContractRebuild bool
	BuildMetadata          func(context.Context, []sourcewalk.WalkedFile, graph_store.ContextGraphWriter) (map[string]int64, graph_store.RepoIndexState, error)
}

// SwapResult describes a graph swap and its resources.
type SwapResult struct {
	Active            bool
	Shadow            *graph_memory.Graph
	Disk              graph_store.ContextGraphWriter
	Sidecars          *graph_store.SidecarSnapshot
	MetadataCommitted bool
}

// PublishGraph atomically publishes an already prepared staged graph.
// Memory graphs are replaced directly; persistent graphs use the scoped shadow
// loader and rollbackable batch drain path.
func (m *Manager) PublishGraph(ctx context.Context, stage *graph_memory.Graph, files []sourcewalk.WalkedFile, sidecars graph_store.SidecarSnapshot) error {
	if target, ok := m.Graph.(*graph_memory.Graph); ok {
		return target.ReplaceFromContext(ctx, stage)
	}
	filtered, err := incremental.RepositorySidecars(ctx, stage, sidecars, m.WorkspaceID, m.RepoPrefix)
	if err != nil {
		return fmt.Errorf("filter repository sidecars: %w", err)
	}
	if _, err := publicationBackend(m.Graph); err != nil {
		return err
	}
	projection, err := RepositoryProjection(ctx, stage, m.WorkspaceID, m.RepoPrefix)
	if err != nil {
		return fmt.Errorf("build repository projection: %w", err)
	}
	result := SwapResult{Active: true, Shadow: projection, Disk: m.Graph, Sidecars: &filtered}
	return m.Drain(ctx, &result, files)
}

// Swap prepares a cold-start memory graph for later atomic publication.
//
// Trigger conditions (all three must be satisfied):
//  1. The disk store supports scoped atomic publication
//  2. This is the first full index for the current Indexer instance (indexCount==0),
//     or the persisted context contract requires replacement
//  3. The file count does not exceed the MaxFileCount() threshold
//
// An active result retains the disk store so the owner can restore its graph and resolver.
func (m *Manager) Swap(ctx context.Context, fileCount int) (SwapResult, error) {
	if m.Logger == nil {
		m.Logger = logging.Nop()
	}
	_, loaderOK := m.Graph.(graph_store.ShadowLoadCapable)
	firstIndex := m.IndexCount == nil || m.IndexCount.Load() == 0
	belowMax := fileCount <= MaxFileCount()
	replaceRepo := firstIndex || m.ContextContractRebuild
	if m.Logger != nil {
		m.Logger.InfoContext(ctx, "indexer: shadow-swap decision",
			slog.String("repo", m.RepoPrefix),
			slog.Bool("shadow_load_capable", loaderOK),
			slog.Bool("first_index", firstIndex),
			slog.Bool("context_contract_rebuild", m.ContextContractRebuild),
			slog.Int("files", fileCount),
			slog.Int("shadow_max_files", MaxFileCount()),
			slog.Bool("below_shadow_max", belowMax),
			slog.Bool("shadow_taken", loaderOK && replaceRepo && belowMax),
		)
	}
	if !loaderOK || !replaceRepo || !belowMax {
		if m.ContextContractRebuild {
			return SwapResult{}, fmt.Errorf("indexer: stale context contract requires a scoped shadow-capable store")
		}
		return SwapResult{}, nil
	}
	if _, err := publicationBackend(m.Graph); err != nil {
		return SwapResult{}, err
	}
	return SwapResult{
		Active: true, Shadow: graph_memory.New(), Disk: m.Graph,
	}, nil
}
