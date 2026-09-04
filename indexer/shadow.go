package indexer

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/internal/logging"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// shadowMaxFileCountDefault is the default max file count threshold that triggers the in-memory shadow graph swap.
// Beyond this threshold, the indexer operates directly on the disk store to avoid excessive memory usage.
// Can be overridden via the GORTEX_SHADOW_MAX_FILES environment variable.
const shadowMaxFileCountDefault = 500_000

// shadowMaxFileCount returns the max file count threshold for the shadow graph.
// Checks the GORTEX_SHADOW_MAX_FILES environment variable first; returns the default if not set.
func shadowMaxFileCount() int {
	if s := os.Getenv("GORTEX_SHADOW_MAX_FILES"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			return n
		}
	}
	return shadowMaxFileCountDefault
}

// shadowSwapResult is the return value of maybeShadowSwap, encapsulating the shadow graph swap state.
type shadowSwapResult struct {
	// active indicates whether the shadow graph swap occurred
	active bool
	// shadow is the pure in-memory shadow graph (valid only when active=true)
	shadow *graph_memory.Graph
	// disk is the original disk target store (valid only when active=true)
	disk graph_store.ContextGraphWriter
	// shadowLoader is the shadow-transfer capability of disk (valid only when active=true)
	shadowLoader graph_store.ShadowLoadCapable
	// scopedLoader atomically replaces the repository during the shadow load.
	scopedLoader graph_store.ScopedShadowLoadCapable
	// metadataWriter keeps file mtimes and freshness state in the replacement transaction.
	metadataWriter    graph_store.ScopedShadowMetadataWriter
	sidecars          *graph_store.SidecarSnapshot
	metadataCommitted bool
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
func (idx *Indexer) maybeShadowSwap(ctx context.Context, fileCount int) (shadowSwapResult, error) {
	if idx.logger == nil {
		idx.logger = logging.Nop()
	}
	repoPrefix := idx.prectx.Repo.RepoPrefix
	loader, loaderOK := idx.graph.(graph_store.ShadowLoadCapable)
	scopedLoader, scopedOK := idx.graph.(graph_store.ScopedShadowLoadCapable)
	metadataWriter, _ := idx.graph.(graph_store.ScopedShadowMetadataWriter)
	firstIndex := idx.indexCount.Load() == 0
	belowMax := fileCount <= shadowMaxFileCount()
	replaceRepo := firstIndex || idx.contextContractRebuild
	if idx.logger != nil {
		idx.logger.InfoContext(ctx, "indexer: shadow-swap decision",
			slog.String("repo", repoPrefix),
			slog.Bool("shadow_load_capable", loaderOK),
			slog.Bool("first_index", firstIndex),
			slog.Bool("context_contract_rebuild", idx.contextContractRebuild),
			slog.Int("files", fileCount),
			slog.Int("shadow_max_files", shadowMaxFileCount()),
			slog.Bool("below_shadow_max", belowMax),
			slog.Bool("shadow_taken", loaderOK && replaceRepo && belowMax),
		)
	}
	if !loaderOK || !replaceRepo || !belowMax {
		if idx.contextContractRebuild {
			return shadowSwapResult{}, fmt.Errorf("indexer: stale context contract requires a scoped shadow-capable store")
		}
		return shadowSwapResult{}, nil
	}
	if idx.contextContractRebuild && metadataWriter == nil {
		return shadowSwapResult{}, fmt.Errorf("indexer: stale context contract requires atomic shadow metadata support")
	}
	nodeCount, err := graph_store.ReadNodeCountStrict(ctx, idx.graph)
	if err != nil {
		return shadowSwapResult{}, fmt.Errorf("read graph node count: %w", err)
	}
	if nodeCount > 0 && !scopedOK {
		return shadowSwapResult{}, fmt.Errorf("indexer: existing repository requires scoped shadow loading")
	}
	idx.indexCount.Add(1)
	diskStore := idx.graph
	shadow := graph_memory.New()
	// Switch idx.graph to point to the in-memory shadow graph
	idx.graph = shadow
	// Switch the resolver to also point to the shadow graph (otherwise ResolveAll reads an empty disk graph and skips all resolution passes)
	if idx.resolver != nil {
		idx.resolver.SetGraph(shadow)
	}
	// Note: bulkVectorSink has been removed (vector embedding feature was trimmed)
	return shadowSwapResult{
		active:         true,
		shadow:         shadow,
		disk:           diskStore,
		shadowLoader:   loader,
		scopedLoader:   scopedLoader,
		metadataWriter: metadataWriter,
	}, nil
}

// restoreShadow restores idx.graph to the original disk store on error, without performing BulkLoad.
// The disk store remains empty (clean state) rather than containing partial data.
func (idx *Indexer) restoreShadow(res shadowSwapResult) {
	if !res.active {
		return
	}
	idx.graph = res.disk
	// Note: bulkVectorSink has been removed
	if idx.resolver != nil {
		idx.resolver.SetGraph(res.disk)
	}
}

// drainShadow writes the in-memory shadow graph to the disk store via BulkLoad.
// Extracts nodes and edges from the shadow graph in batches (100k per batch) to avoid peak memory spikes.
// On success, restores idx.graph to the disk store and cleans up bulkVectorSink.
// If BulkLoad fails, returns an error; the caller should treat this as the IndexCtx return error.
func (idx *Indexer) drainShadow(ctx context.Context, res *shadowSwapResult, metadataFiles ...[]walkedFile) error {
	if idx.logger == nil {
		idx.logger = logging.Nop()
	}
	if !res.active {
		return nil
	}
	repoPrefix := idx.prectx.Repo.RepoPrefix
	repository := scope.RepositoryScope{WorkspaceID: idx.prectx.Repo.WorkspaceID, RepoPrefix: repoPrefix}
	chunkSize := shadowDrainChunkSize()
	shadowNodes, err := graph_store.ReadNodeCountStrict(ctx, res.shadow)
	if err != nil {
		return fmt.Errorf("read shadow node count: %w", err)
	}
	shadowEdges, err := graph_store.ReadEdgeCountStrict(ctx, res.shadow)
	if err != nil {
		return fmt.Errorf("read shadow edge count: %w", err)
	}
	idx.logger.InfoContext(ctx, "indexer: drain start (shadow → disk)",
		slog.String("repo", repoPrefix),
		slog.Int("shadow_nodes", shadowNodes),
		slog.Int("shadow_edges", shadowEdges),
	)
	var shadowMtimes map[string]int64
	var shadowState graph_store.RepoIndexState
	sidecars := res.sidecars
	if sidecars == nil {
		snapshot, err := res.shadow.SidecarSnapshotContext(ctx)
		if err != nil {
			return fmt.Errorf("read shadow sidecars: %w", err)
		}
		sidecars = &snapshot
	}
	if res.metadataWriter != nil && len(metadataFiles) > 0 {
		var err error
		shadowMtimes, shadowState, err = idx.buildIndexMetadata(ctx, metadataFiles[0], res.shadow)
		if err != nil {
			return fmt.Errorf("indexer: build shadow metadata: %w", err)
		}
	}
	if res.scopedLoader != nil {
		if err := res.scopedLoader.BeginShadowLoadForRepoContext(ctx, repository); err != nil {
			return fmt.Errorf("indexer: begin scoped shadow load: %w", err)
		}
	} else {
		if err := res.shadowLoader.BeginShadowLoadContext(ctx); err != nil {
			return fmt.Errorf("indexer: begin shadow load: %w", err)
		}
	}
	batchWriter, batched := res.disk.(graph_store.ShadowBatchWriter)
	committed := false
	if batched {
		defer func() {
			if !committed {
				_ = batchWriter.AbortShadowLoadContext(context.WithoutCancel(ctx))
			}
		}()
	}
	// Batch-migrate nodes
	nodeBuf := make([]*basetypes.Node, 0, chunkSize)
	nodeIDMap := make(map[string]string)
	nodeBatches := 0
	nodeRows := 0
	nodeWriteDuration := time.Duration(0)
	for n := range res.shadow.DrainNodes() {
		oldID := ""
		if n != nil {
			oldID = n.ID
		}
		if err := normalizeScopedNode(n, repoPrefix, idx.prectx.Repo.WorkspaceID); err != nil {
			return fmt.Errorf("indexer: normalize shadow node: %w", err)
		}
		if n != nil && oldID != "" && oldID != n.ID {
			nodeIDMap[oldID] = n.ID
		}
		nodeBuf = append(nodeBuf, n)
		if len(nodeBuf) >= chunkSize {
			started := time.Now()
			if err := flushShadowBatch(ctx, res.disk, batchWriter, nodeBuf, nil); err != nil {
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
		if err := flushShadowBatch(ctx, res.disk, batchWriter, nodeBuf, nil); err != nil {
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
	for e := range res.shadow.DrainEdges() {
		if e != nil {
			if id, ok := nodeIDMap[e.From]; ok {
				e.From = id
			}
			if id, ok := nodeIDMap[e.To]; ok {
				e.To = id
			}
			rewriteCandidateMetadataIDs(e, nodeIDMap)
			if err := normalizeScopedEdge(e, repoPrefix, idx.prectx.Repo.WorkspaceID); err != nil {
				return fmt.Errorf("indexer: normalize shadow edge: %w", err)
			}
		}
		edgeBuf = append(edgeBuf, e)
		if len(edgeBuf) >= chunkSize {
			started := time.Now()
			if err := flushShadowBatch(ctx, res.disk, batchWriter, nil, edgeBuf); err != nil {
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
		if err := flushShadowBatch(ctx, res.disk, batchWriter, nil, edgeBuf); err != nil {
			return fmt.Errorf("indexer: drain edges (final): %w", err)
		}
		edgeWriteDuration += time.Since(started)
		edgeBatches++
		edgeRows += len(edgeBuf)
	}
	bindingStarted := time.Now()
	bindings := res.shadow.DrainImportBindings()
	scopedWriter, scopedBindings := res.disk.(graph_store.ScopedShadowBatchWriter)
	if res.scopedLoader != nil && scopedBindings && len(bindings) > 0 {
		if err := scopedWriter.AddShadowImportBindingsContext(ctx, bindings); err != nil {
			return fmt.Errorf("indexer: stage shadow import bindings: %w", err)
		}
	}
	bindingDuration := time.Since(bindingStarted)
	if res.metadataWriter != nil && len(metadataFiles) > 0 {
		if err := res.metadataWriter.AddShadowMetadataContext(ctx, shadowMtimes, shadowState); err != nil {
			return fmt.Errorf("indexer: stage shadow metadata: %w", err)
		}
	}
	if sidecars != nil {
		writer, ok := res.disk.(graph_store.ScopedShadowSidecarWriter)
		if !ok {
			return fmt.Errorf("indexer: disk store does not support atomic sidecar publication")
		}
		if err := writer.AddShadowSidecarsContext(ctx, *sidecars); err != nil {
			return fmt.Errorf("indexer: stage shadow sidecars: %w", err)
		}
	}
	commitStarted := time.Now()
	if ferr := res.shadowLoader.FinishShadowLoadContext(ctx); ferr != nil {
		return fmt.Errorf("indexer: finish shadow load: %w", ferr)
	}
	commitDuration := time.Since(commitStarted)
	committed = true
	if res.metadataWriter != nil && len(metadataFiles) > 0 {
		res.metadataCommitted = true
	}
	if len(bindings) > 0 && !(res.scopedLoader != nil && scopedBindings) {
		writer, ok := res.disk.(graph_store.ScopedImportBindingWriter)
		if !ok {
			return fmt.Errorf("indexer: drain import bindings: disk store does not support import bindings")
		}
		if err := writer.UpsertImportBindingsInScopeContext(ctx, bindings); err != nil {
			return fmt.Errorf("indexer: drain import bindings: %w", err)
		}
	}
	idx.logger.InfoContext(ctx, "indexer: drain complete",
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
	// Restore idx.graph to the disk store
	idx.graph = res.disk
	// Note: bulkVectorSink has been removed
	if idx.resolver != nil {
		idx.resolver.SetGraph(res.disk)
	}
	return nil
}

const (
	defaultShadowDrainChunkSize = 100_000
	minShadowDrainChunkSize     = 1_000
	maxShadowDrainChunkSize     = 1_000_000
)

// shadowDrainChunkSize returns the prepared-statement batch size used by drainShadow.
// The default preserves the production behavior; the environment override exists for
// repeatable SQLite throughput and memory experiments.
func shadowDrainChunkSize() int {
	value := os.Getenv("GORTEX_SHADOW_BATCH_SIZE")
	if value == "" {
		return defaultShadowDrainChunkSize
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < minShadowDrainChunkSize || parsed > maxShadowDrainChunkSize {
		return defaultShadowDrainChunkSize
	}
	return parsed
}

// flushNodeBatch writes a slice of nodes to the store via AddBatch.
func flushNodeBatch(ctx context.Context, g graph_store.MutationWriter, buf []*basetypes.Node) error {
	return g.AddBatchContext(ctx, buf, nil)
}

// flushEdgeBatch writes a slice of edges to the store via AddBatch.
func flushEdgeBatch(ctx context.Context, g graph_store.MutationWriter, buf []*basetypes.Edge) error {
	return g.AddBatchContext(ctx, nil, buf)
}

// flushShadowBatch uses one backend transaction when the store supports it.
func flushShadowBatch(ctx context.Context, g graph_store.MutationWriter, writer graph_store.ShadowBatchWriter, nodes []*basetypes.Node, edges []*basetypes.Edge) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if writer != nil {
		return writer.AddShadowBatchContext(ctx, nodes, edges)
	}
	if len(nodes) > 0 {
		return flushNodeBatch(ctx, g, nodes)
	}
	return flushEdgeBatch(ctx, g, edges)
}
