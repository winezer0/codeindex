package shadow

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/internal/graphboundary"
	"github.com/winezer0/codeindex/indexer/internal/incremental"
	"github.com/winezer0/codeindex/indexer/internal/sourcewalk"
	"github.com/winezer0/codeindex/internal/logging"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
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
	ShadowLoader      graph_store.ShadowLoadCapable
	ScopedLoader      graph_store.ScopedShadowLoadCapable
	MetadataWriter    graph_store.ScopedShadowMetadataWriter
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
	if err := requireAtomicPublication(m.Graph); err != nil {
		return err
	}
	loader := m.Graph.(graph_store.ShadowLoadCapable)
	scopedLoader := m.Graph.(graph_store.ScopedShadowLoadCapable)
	projection, err := RepositoryProjection(ctx, stage, m.WorkspaceID, m.RepoPrefix)
	if err != nil {
		return fmt.Errorf("build repository projection: %w", err)
	}
	metadataWriter := m.Graph.(graph_store.ScopedShadowMetadataWriter)
	result := SwapResult{Active: true, Shadow: projection, Disk: m.Graph, ShadowLoader: loader, ScopedLoader: scopedLoader, MetadataWriter: metadataWriter, Sidecars: &filtered}
	return m.Drain(ctx, &result, files)
}

// maybeShadowSwap performs a cold-start shadow graph swap when conditions are met:
// replaces idx.graph with a pure in-memory graph, so all subsequent parse/resolver operations run in memory (nanosecond latency).
// At the end of IndexCtx, the memory graph is BulkLoaded to the disk store via drainShadow.
//
// Trigger conditions (all three must be satisfied):
//  1. The disk store implements the ShadowLoadCapable interface
//  2. This is the first full index for the current Indexer instance (indexCount==0),
//     or the persisted context contract requires replacement
//  3. The file count does not exceed the shadowMaxFileCount() threshold
//
// When returning shadowSwapResult.active=false, the caller needs no cleanup.
// When returning active=true, the caller is responsible for calling restoreShadow or drainShadow before IndexCtx returns (regardless of errors).
func (m *Manager) Swap(ctx context.Context, fileCount int) (SwapResult, error) {
	if m.Logger == nil {
		m.Logger = logging.Nop()
	}
	loader, loaderOK := m.Graph.(graph_store.ShadowLoadCapable)
	scopedLoader, _ := m.Graph.(graph_store.ScopedShadowLoadCapable)
	metadataWriter, _ := m.Graph.(graph_store.ScopedShadowMetadataWriter)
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
	if err := requireAtomicPublication(m.Graph); err != nil {
		return SwapResult{}, err
	}
	return SwapResult{
		Active: true, Shadow: graph_memory.New(), Disk: m.Graph,
		ShadowLoader: loader, ScopedLoader: scopedLoader, MetadataWriter: metadataWriter,
	}, nil
}

// Restore returns the original disk store without modifying its published snapshot.
func (m *Manager) Restore(res SwapResult) graph_store.ContextGraphWriter {
	if !res.Active {
		return m.Graph
	}
	return res.Disk
}

// Drain publishes bounded detached batches and retains the source until commit succeeds.
func (m *Manager) Drain(ctx context.Context, res *SwapResult, metadataFiles ...[]sourcewalk.WalkedFile) (err error) {
	if m.Logger == nil {
		m.Logger = logging.Nop()
	}
	if !res.Active {
		return nil
	}
	if err := requireAtomicPublication(res.Disk); err != nil {
		return err
	}
	res.ScopedLoader = res.Disk.(graph_store.ScopedShadowLoadCapable)
	res.MetadataWriter = res.Disk.(graph_store.ScopedShadowMetadataWriter)
	repoPrefix := m.RepoPrefix
	repository := scope.RepositoryScope{WorkspaceID: m.WorkspaceID, RepoPrefix: repoPrefix}
	chunkSize := DrainBatch()
	shadowNodes, err := graph_store.ReadNodeCountStrict(ctx, res.Shadow)
	if err != nil {
		return fmt.Errorf("read shadow node count: %w", err)
	}
	shadowEdges, err := graph_store.ReadEdgeCountStrict(ctx, res.Shadow)
	if err != nil {
		return fmt.Errorf("read shadow edge count: %w", err)
	}
	m.Logger.InfoContext(ctx, "indexer: drain start (shadow → disk)",
		slog.String("repo", repoPrefix),
		slog.Int("shadow_nodes", shadowNodes),
		slog.Int("shadow_edges", shadowEdges),
	)
	var shadowMtimes map[string]int64
	var shadowState graph_store.RepoIndexState
	sidecars := res.Sidecars
	if sidecars == nil {
		snapshot, err := res.Shadow.SidecarSnapshotContext(ctx)
		if err != nil {
			return fmt.Errorf("read shadow sidecars: %w", err)
		}
		sidecars = &snapshot
	}
	if res.MetadataWriter != nil && len(metadataFiles) > 0 && m.BuildMetadata != nil {
		var err error
		shadowMtimes, shadowState, err = m.BuildMetadata(ctx, metadataFiles[0], res.Shadow)
		if err != nil {
			return fmt.Errorf("indexer: build shadow metadata: %w", err)
		}
	}
	if err := res.ScopedLoader.BeginShadowLoadForRepoContext(ctx, repository); err != nil {
		return fmt.Errorf("indexer: begin scoped shadow load: %w", err)
	}
	batchWriter := res.Disk.(graph_store.ShadowBatchWriter)
	committed := false
	defer func() {
		if !committed {
			err = errors.Join(err, batchWriter.AbortShadowLoadContext(context.WithoutCancel(ctx)))
		}
	}()
	// Batch-migrate nodes
	nodeBuf := make([]*basetypes.Node, 0, chunkSize)
	nodeIDMap := make(map[string]string)
	nodeBatches := 0
	nodeRows := 0
	nodeWriteDuration := time.Duration(0)
	for n := range res.Shadow.SnapshotNodes() {
		oldID := ""
		if n != nil {
			oldID = n.ID
		}
		if err := graphboundary.NormalizeScopedNode(n, repoPrefix, m.WorkspaceID); err != nil {
			return fmt.Errorf("indexer: normalize shadow node: %w", err)
		}
		if n != nil && oldID != "" && oldID != n.ID {
			nodeIDMap[oldID] = n.ID
		}
		nodeBuf = append(nodeBuf, n)
		if len(nodeBuf) >= chunkSize {
			started := time.Now()
			if err := batchWriter.AddShadowBatchContext(ctx, nodeBuf, nil); err != nil {
				return fmt.Errorf("indexer: drain nodes: %w", err)
			}
			nodeWriteDuration += time.Since(started)
			nodeBatches++
			nodeRows += len(nodeBuf)
			nodeBuf = nodeBuf[:0]
		}
	}
	if len(nodeBuf) > 0 {
		started := time.Now()
		if err := batchWriter.AddShadowBatchContext(ctx, nodeBuf, nil); err != nil {
			return fmt.Errorf("indexer: drain nodes (final): %w", err)
		}
		nodeWriteDuration += time.Since(started)
		nodeBatches++
		nodeRows += len(nodeBuf)
	}
	// Batch-migrate edges
	edgeBuf := make([]*basetypes.Edge, 0, chunkSize)
	edgeBatches := 0
	edgeRows := 0
	edgeWriteDuration := time.Duration(0)
	for e := range res.Shadow.SnapshotEdges() {
		if e != nil {
			if id, ok := nodeIDMap[e.From]; ok {
				e.From = id
			}
			if id, ok := nodeIDMap[e.To]; ok {
				e.To = id
			}
			graphboundary.RewriteCandidateMetadataIDs(e, nodeIDMap)
			if err := graphboundary.NormalizeScopedEdge(e, repoPrefix, m.WorkspaceID); err != nil {
				return fmt.Errorf("indexer: normalize shadow edge: %w", err)
			}
		}
		edgeBuf = append(edgeBuf, e)
		if len(edgeBuf) >= chunkSize {
			started := time.Now()
			if err := batchWriter.AddShadowBatchContext(ctx, nil, edgeBuf); err != nil {
				return fmt.Errorf("indexer: drain edges: %w", err)
			}
			edgeWriteDuration += time.Since(started)
			edgeBatches++
			edgeRows += len(edgeBuf)
			edgeBuf = edgeBuf[:0]
		}
	}
	if len(edgeBuf) > 0 {
		started := time.Now()
		if err := batchWriter.AddShadowBatchContext(ctx, nil, edgeBuf); err != nil {
			return fmt.Errorf("indexer: drain edges (final): %w", err)
		}
		edgeWriteDuration += time.Since(started)
		edgeBatches++
		edgeRows += len(edgeBuf)
	}
	bindingStarted := time.Now()
	bindings := res.Shadow.SnapshotImportBindings()
	scopedWriter := res.Disk.(graph_store.ScopedShadowBatchWriter)
	if len(bindings) > 0 {
		if err := scopedWriter.AddShadowImportBindingsContext(ctx, bindings); err != nil {
			return fmt.Errorf("indexer: stage shadow import bindings: %w", err)
		}
	}
	bindingDuration := time.Since(bindingStarted)
	if res.MetadataWriter != nil && len(metadataFiles) > 0 {
		if err := res.MetadataWriter.AddShadowMetadataContext(ctx, shadowMtimes, shadowState); err != nil {
			return fmt.Errorf("indexer: stage shadow metadata: %w", err)
		}
	}
	writer := res.Disk.(graph_store.ScopedShadowSidecarWriter)
	if err := writer.AddShadowSidecarsContext(ctx, *sidecars); err != nil {
		return fmt.Errorf("indexer: stage shadow sidecars: %w", err)
	}
	commitStarted := time.Now()
	if ferr := res.ShadowLoader.FinishShadowLoadContext(ctx); ferr != nil {
		return fmt.Errorf("indexer: finish shadow load: %w", ferr)
	}
	commitDuration := time.Since(commitStarted)
	committed = true
	if res.MetadataWriter != nil && len(metadataFiles) > 0 {
		res.MetadataCommitted = true
	}
	res.Shadow.ReleaseSnapshot()
	res.Sidecars = nil
	m.Logger.InfoContext(ctx, "indexer: drain complete",
		slog.String("repo", repoPrefix),
		slog.Int("node_batches", nodeBatches),
		slog.Int("node_rows", nodeRows),
		slog.Int64("node_write_ms", nodeWriteDuration.Milliseconds()),
		slog.Int("edge_batches", edgeBatches),
		slog.Int("edge_rows", edgeRows),
		slog.Int64("edge_write_ms", edgeWriteDuration.Milliseconds()),
		slog.Int64("commit_ms", commitDuration.Milliseconds()),
		slog.Int("import_bindings", len(bindings)),
		slog.Int64("import_bindings_ms", bindingDuration.Milliseconds()),
	)
	return nil
}

const atomicPublicationUnavailable = "indexer: backend requires scoped rollbackable batches, bindings, sidecars and metadata"

// requireAtomicPublication rejects incomplete backends before publication starts.
func requireAtomicPublication(store graph_store.ContextGraphWriter) error {
	_, loader := store.(graph_store.ScopedShadowLoadCapable)
	_, batch := store.(graph_store.ShadowBatchWriter)
	_, bindings := store.(graph_store.ScopedShadowBatchWriter)
	_, sidecars := store.(graph_store.ScopedShadowSidecarWriter)
	_, metadata := store.(graph_store.ScopedShadowMetadataWriter)
	if !loader || !batch || !bindings || !sidecars || !metadata {
		return fmt.Errorf(atomicPublicationUnavailable)
	}
	return nil
}
