package graph_memory

import (
	"sync"
	"sync/atomic"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graphsidecar"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// Graph is a thread-safe in-memory code knowledge graph.
// Internally shards data by node ID hash; write operations targeting different
// nodes can execute concurrently, improving throughput.
type Graph struct {
	// Data shard array; the number of shards is controlled by numShards.
	shards         [numShards]*shard
	snapshotMu     sync.RWMutex
	resolutionGate chan struct{}

	// edgeIdentityRevisions: edge identity revision counter.
	// Counts how many times the provenance identity (Origin) was upgraded or downgraded
	// while the logical primary key (source / target / kind / file / line) remained unchanged.
	// Two scenarios trigger the counter: an explicit in-place provenance mutation via
	// SetEdgeProvenance, and a re-add of the same logical edge with updated provenance.
	// This counter is usable for behavioral auditing; any provenance change is guaranteed
	// to increment the value.
	edgeIdentityRevisions atomic.Int64

	// edgeMutGen: edge mutation version number.
	// Incremented whenever nodes or edge identity, provenance, or projection
	// evidence changes.
	// Used to validate the full edge query cache, avoiding repeated generation of
	// massive edge snapshots and optimizing query performance.
	edgeMutGen atomic.Uint64

	// Full edge cache: read-write lock, cached data, and cache version number.
	allEdgesCacheMu  sync.Mutex
	allEdgesCache    []*basetypes.Edge
	allEdgesCacheGen uint64

	// Code churn enrichment data (in-memory cache).
	churnEnrichMu sync.Mutex
	churnEnrich   map[scopedNodeKey]graphsidecar.Churn

	// Coverage enrichment data (in-memory cache).
	coverageEnrichMu sync.Mutex
	coverageEnrich   map[scopedNodeKey]graphsidecar.Coverage

	// Version / release enrichment data (in-memory cache).
	releaseEnrichMu sync.Mutex
	releaseEnrich   map[scopedNodeKey]graphsidecar.Release

	// Code-line ownership / blame enrichment data (in-memory cache).
	blameEnrichMu sync.Mutex
	blameEnrich   map[scopedNodeKey]graphsidecar.Blame

	// Constant value store: records the literal value, owning file, and repo prefix
	// of constant-typed nodes. Supports file-scoped cleanup; independent lock for
	// concurrency safety.
	constValuesMu sync.Mutex
	constValues   map[scopedNodeKey]constValueEntry

	importBindingsMu sync.RWMutex
	importBindings   map[string][]graph_store.ImportBinding

	scopesMu      sync.RWMutex
	scopes        map[string]scope.CodeScope
	scopesByTuple map[scopeTuple]string
}

// constValueEntry is a single in-memory constant data record.
// Records the constant's owning scope, file path (supporting file-scoped
// cleanup), and literal value.
type constValueEntry struct {
	scopeID  string // owning complete code scope
	filePath string // file path where the constant resides
	value    string // constant literal value
}

type scopedNodeKey struct {
	scopeID string
	nodeID  string
}

func newScopedNodeKey(scopeID, nodeID string) scopedNodeKey {
	return scopedNodeKey{scopeID: scopeID, nodeID: nodeID}
}

// Compile-time interface assertion: verifies that the in-memory Graph fully
// implements the Store primary storage interface. If the method signatures,
// parameters, or return values of Graph's methods diverge from the interface
// definition, the compiler reports an error immediately — surfacing problems
// early before a different storage implementation is swapped in at runtime.
var _ graph_store.Store = (*Graph)(nil)

// Compile-time interface assertion: verifies that the in-memory Graph fully
// implements all symbol / enrichment data read/write interfaces. Guarantees
// functional consistency so the test suite can reuse the same code logic for
// both memory and on-disk storage backends.
var (
	_ graphsidecar.ChurnWriter               = (*Graph)(nil)
	_ graphsidecar.ChurnReader               = (*Graph)(nil)
	_ graphsidecar.CoverageWriter            = (*Graph)(nil)
	_ graphsidecar.CoverageReader            = (*Graph)(nil)
	_ graphsidecar.ReleaseWriter             = (*Graph)(nil)
	_ graphsidecar.ReleaseReader             = (*Graph)(nil)
	_ graphsidecar.BlameWriter               = (*Graph)(nil)
	_ graphsidecar.BlameReader               = (*Graph)(nil)
	_ graph_store.ContextConstantValueWriter = (*Graph)(nil)
	_ graph_store.ContextConstantValueReader = (*Graph)(nil)
	_ graph_store.ContextAnalysisReader      = (*Graph)(nil)
	_ graph_store.ScopeRegistry              = (*Graph)(nil)
)
