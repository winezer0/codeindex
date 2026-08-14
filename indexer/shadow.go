package indexer

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"go.uber.org/zap"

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
	disk graph_store.Store
	// shadowLoader is the shadow-transfer capability of disk (valid only when active=true)
	shadowLoader graph_store.ShadowLoadCapable
}

// maybeShadowSwap performs a cold-start shadow graph swap when conditions are met:
// replaces idx.graph with a pure in-memory graph, so all subsequent parse/resolver operations run in memory (nanosecond latency).
// At the end of IndexCtx, the memory graph is BulkLoaded to the disk store via drainShadow.
//
// Trigger conditions (all three must be satisfied):
//  1. The disk store implements the ShadowLoadCapable interface
//  2. This is the first full index for the current Indexer instance (indexCount==0)
//  3. The file count does not exceed the shadowMaxFileCount() threshold
//
// When returning shadowSwapResult.active=false, the caller needs no cleanup.
// When returning active=true, the caller is responsible for calling restoreShadow or drainShadow before IndexCtx returns (regardless of errors).
func (idx *Indexer) maybeShadowSwap(fileCount int) shadowSwapResult {
	repoPrefix := idx.prectx.Repo.RepoPrefix
	loader, loaderOK := idx.graph.(graph_store.ShadowLoadCapable)
	firstIndex := idx.indexCount.Load() == 0
	belowMax := fileCount <= shadowMaxFileCount()

	idx.logger.Info("indexer: shadow-swap decision",
		zap.String("repo", repoPrefix),
		zap.Bool("shadow_load_capable", loaderOK),
		zap.Bool("first_index", firstIndex),
		zap.Int("files", fileCount),
		zap.Int("shadow_max_files", shadowMaxFileCount()),
		zap.Bool("below_shadow_max", belowMax),
		zap.Bool("shadow_taken", loaderOK && firstIndex && belowMax),
	)

	if !loaderOK || !firstIndex || !belowMax {
		return shadowSwapResult{}
	}

	// Warm-restart safety: evict stale data for this repo to ensure the BulkLoad INSERT-only path does not conflict.
	if idx.graph.NodeCount() > 0 {
		if n, e := idx.graph.EvictRepo(repoPrefix); n > 0 || e > 0 {
			idx.logger.Info("indexer: evicted stale repo rows before bulk reload (warm restart)",
				zap.String("repo", repoPrefix),
				zap.Int("nodes", n), zap.Int("edges", e))
		}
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
		active:       true,
		shadow:       shadow,
		disk:         diskStore,
		shadowLoader: loader,
	}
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
func (idx *Indexer) drainShadow(res shadowSwapResult) error {
	if !res.active {
		return nil
	}
	repoPrefix := idx.prectx.Repo.RepoPrefix

	chunkSize := shadowDrainChunkSize()

	idx.logger.Info("indexer: drain start (shadow → disk)",
		zap.String("repo", repoPrefix),
		zap.Int("shadow_nodes", res.shadow.NodeCount()),
		zap.Int("shadow_edges", res.shadow.EdgeCount()),
	)

	res.shadowLoader.BeginShadowLoad()
	batchWriter, batched := res.disk.(graph_store.ShadowBatchWriter)
	committed := false
	if batched {
		defer func() {
			if !committed {
				batchWriter.AbortShadowLoad()
			}
		}()
	}

	// Batch-migrate nodes
	nodeBuf := make([]*basetypes.Node, 0, chunkSize)
	nodeBatches := 0
	nodeRows := 0
	nodeWriteDuration := time.Duration(0)
	for n := range res.shadow.DrainNodes() {
		nodeBuf = append(nodeBuf, n)
		if len(nodeBuf) >= chunkSize {
			started := time.Now()
			if err := flushShadowBatch(res.disk, batchWriter, nodeBuf, nil); err != nil {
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
		if err := flushShadowBatch(res.disk, batchWriter, nodeBuf, nil); err != nil {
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
		edgeBuf = append(edgeBuf, e)
		if len(edgeBuf) >= chunkSize {
			started := time.Now()
			if err := flushShadowBatch(res.disk, batchWriter, nil, edgeBuf); err != nil {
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
		if err := flushShadowBatch(res.disk, batchWriter, nil, edgeBuf); err != nil {
			return fmt.Errorf("indexer: drain edges (final): %w", err)
		}
		edgeWriteDuration += time.Since(started)
		edgeBatches++
		edgeRows += len(edgeBuf)
	}

	commitStarted := time.Now()
	if ferr := res.shadowLoader.FinishShadowLoad(); ferr != nil {
		return fmt.Errorf("indexer: finish shadow load: %w", ferr)
	}
	commitDuration := time.Since(commitStarted)
	committed = true

	bindingStarted := time.Now()
	bindings := res.shadow.DrainImportBindings()
	if len(bindings) > 0 {
		writer, ok := res.disk.(graph_store.ImportBindingWriter)
		if !ok {
			return fmt.Errorf("indexer: drain import bindings: disk store does not support import bindings")
		}
		if err := writer.UpsertImportBindings(bindings); err != nil {
			return fmt.Errorf("indexer: drain import bindings: %w", err)
		}
	}
	bindingDuration := time.Since(bindingStarted)

	idx.logger.Info("indexer: drain complete",
		zap.String("repo", repoPrefix),
		zap.Int("node_batches", nodeBatches),
		zap.Int("node_rows", nodeRows),
		zap.Int64("node_write_ms", nodeWriteDuration.Milliseconds()),
		zap.Int("edge_batches", edgeBatches),
		zap.Int("edge_rows", edgeRows),
		zap.Int64("edge_write_ms", edgeWriteDuration.Milliseconds()),
		zap.Int64("commit_ms", commitDuration.Milliseconds()),
		zap.Int("import_bindings", len(bindings)),
		zap.Int64("import_bindings_ms", bindingDuration.Milliseconds()),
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
func flushNodeBatch(g graph_store.Store, buf []*basetypes.Node) error {
	g.AddBatch(buf, nil)
	return nil
}

// flushEdgeBatch writes a slice of edges to the store via AddBatch.
func flushEdgeBatch(g graph_store.Store, buf []*basetypes.Edge) error {
	g.AddBatch(nil, buf)
	return nil
}

// flushShadowBatch uses one backend transaction when the store supports it.
func flushShadowBatch(g graph_store.Store, writer graph_store.ShadowBatchWriter, nodes []*basetypes.Node, edges []*basetypes.Edge) error {
	if writer != nil {
		return writer.AddShadowBatch(nodes, edges)
	}
	if len(nodes) > 0 {
		return flushNodeBatch(g, nodes)
	}
	return flushEdgeBatch(g, edges)
}
