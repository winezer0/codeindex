package graph_memory

import (
	"sync"
	"sync/atomic"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// Graph is a thread-safe in-memory code knowledge graph.
// Internally shards data by node ID hash; write operations targeting different
// nodes can execute concurrently, improving throughput.
//
// resolveMu: global mutex dedicated to graph resolution, shared by all resolvers.
// The shard lock only protects routine reads/writes of nodes and edges within a
// single shard; however, full / per-file resolution operations traverse all shards
// and mutate edge targets in place. Concurrent resolution of the same edge by
// multiple resolvers would cause data races, so this global mutex serializes the
// resolution pipeline without affecting ordinary shard reads/writes.
type Graph struct {
	// Data shard array; the number of shards is controlled by numShards.
	shards [numShards]*shard
	// Global mutex for resolution, used to avoid data races from concurrent resolvers.
	resolveMu sync.Mutex

	// edgeIdentityRevisions: edge identity revision counter.
	// Counts how many times the provenance identity (Origin) was upgraded or downgraded
	// while the logical primary key (source / target / kind / file / line) remained unchanged.
	// Two scenarios trigger the counter: an explicit in-place provenance mutation via
	// SetEdgeProvenance, and a re-add of the same logical edge with updated provenance.
	// This counter is usable for behavioral auditing; any provenance change is guaranteed
	// to increment the value.
	edgeIdentityRevisions atomic.Int64

	// edgeMutGen: edge mutation version number.
	// Incremented when an edge is added, deleted, or redirected (primary key changed);
	// provenance-only Origin changes do not trigger an increment.
	// Used to validate the full edge query cache, avoiding repeated generation of
	// massive edge snapshots and optimizing query performance.
	edgeMutGen atomic.Uint64

	// Full edge cache: read-write lock, cached data, and cache version number.
	allEdgesCacheMu  sync.Mutex
	allEdgesCache    []*basetypes.Edge
	allEdgesCacheGen uint64

	// Symbol shingle signature data (MinHash fingerprint set).
	// Stored by node ID, associated with the owning repo prefix, supporting
	// repo-scoped data reset. Both reads and writes perform deep copies to
	// prevent external mutation of internal data; memory and on-disk storage
	// structures are kept consistent.
	cloneShinglesMu sync.Mutex
	cloneShingles   map[string]cloneShingleEntry

	// Code churn enrichment data (in-memory cache).
	churnEnrichMu sync.Mutex
	churnEnrich   map[string]graph_store.ChurnEnrichment

	// Coverage enrichment data (in-memory cache).
	coverageEnrichMu sync.Mutex
	coverageEnrich   map[string]graph_store.CoverageEnrichment

	// Version / release enrichment data (in-memory cache).
	releaseEnrichMu sync.Mutex
	releaseEnrich   map[string]graph_store.ReleaseEnrichment

	// Code-line ownership / blame enrichment data (in-memory cache).
	blameEnrichMu sync.Mutex
	blameEnrich   map[string]graph_store.BlameEnrichment

	// Constant value store: records the literal value, owning file, and repo prefix
	// of constant-typed nodes. Supports file-scoped cleanup; independent lock for
	// concurrency safety.
	constValuesMu sync.Mutex
	constValues   map[string]constValueEntry
}

// cloneShingleEntry is a single in-memory symbol-shingle fingerprint record.
// Stores the owning repo prefix and a deep-copied shingle fingerprint set.
type cloneShingleEntry struct {
	repoPrefix string   // owning repo prefix
	shingles   []uint64 // symbol MinHash shingle fingerprint array
}

// constValueEntry is a single in-memory constant data record.
// Records the constant's owning repo prefix, file path (supporting file-scoped
// cleanup), and literal value.
type constValueEntry struct {
	repoPrefix string // owning repo prefix
	filePath   string // file path where the constant resides
	value      string // constant literal value
}

// Compile-time interface assertion: verifies that the in-memory Graph fully
// implements the Store primary storage interface. If the method signatures,
// parameters, or return values of Graph's methods diverge from the interface
// definition, the compiler reports an error immediately — surfacing problems
// early before a different storage implementation is swapped in at runtime.
var _ graph_store.Store = (*Graph)(nil)

// Compile-time assertion: ensures *Graph fully implements the Reader interface.
// If the interface later adds a method, or *Graph's corresponding method
// signature no longer matches, the compiler reports an error immediately,
// preventing the problem from propagating to distant call sites.
var _ graph_store.Reader = (*Graph)(nil)

// Compile-time interface assertion: verifies that the in-memory Graph fully
// implements all symbol / enrichment data read/write interfaces. Guarantees
// functional consistency so the test suite can reuse the same code logic for
// both memory and on-disk storage backends.
var (
	_ graph_store.CloneShingleWriter       = (*Graph)(nil)
	_ graph_store.CloneShingleReader       = (*Graph)(nil)
	_ graph_store.ChurnEnrichmentWriter    = (*Graph)(nil)
	_ graph_store.ChurnEnrichmentReader    = (*Graph)(nil)
	_ graph_store.CoverageEnrichmentWriter = (*Graph)(nil)
	_ graph_store.CoverageEnrichmentReader = (*Graph)(nil)
	_ graph_store.ReleaseEnrichmentWriter  = (*Graph)(nil)
	_ graph_store.ReleaseEnrichmentReader  = (*Graph)(nil)
	_ graph_store.BlameEnrichmentWriter    = (*Graph)(nil)
	_ graph_store.BlameEnrichmentReader    = (*Graph)(nil)
	_ graph_store.ConstantValueWriter      = (*Graph)(nil)
	_ graph_store.ConstantValueReader      = (*Graph)(nil)
)
