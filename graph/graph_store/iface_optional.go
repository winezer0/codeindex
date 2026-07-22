package graph_store

import (
	"iter"

	"github.com/winezer0/parser/basetypes"
)

// BackendResolver is an optional interface that backends may choose to implement.
// Purpose: delegate batch-processable tasks from the resolver entirely to the backend engine
// (performing a single bulk server-side update at the disk storage layer),
// avoiding round-trips to the Go layer for every resolution decision.
//
// Execution order is critical: earlier rules have higher priority and resolution accuracy than later rules.
// The dispatch entrypoint ResolveAllBulk executes rules strictly in the order defined below.
// For example: in-file calls are bound to declarations within the current file first,
// rather than waiting for the global unique-name stage and incorrectly binding to same-named symbols elsewhere in the repo.
//
// Each method returns the number of pending edges that the current rule has resolved.
// Unimplemented interface methods uniformly return (0, nil); the scheduler skips them and proceeds to the next rule.
// Execution errors are treated as non-fatal: the scheduler logs the error and continues with subsequent rules;
// the Go-layer resolver takes over any remaining edges left unresolved by the bulk phase.
type BackendResolver interface {
	// ResolveSameFile resolves **same-file** unnamed references.
	// Scenario: the target symbol of the name to resolve and the caller are in the same source file.
	// Highest resolution accuracy: same-file declarations are almost never ambiguous.
	ResolveSameFile() (resolved int, err error)

	// ResolveSamePackage resolves **same-package** references.
	// Scenario: the target symbol of the name to resolve and the caller are in the same directory (Go package).
	// Requires matching repo prefixes to ensure the rule only applies within a single code repository.
	ResolveSamePackage() (resolved int, err error)

	// ResolveImportAware resolves **import-based** references.
	// Scenario: the caller file explicitly imports target file F, and the target symbol is located in file F.
	// Relies on the import-relationship adjacency table EdgeImports to perform association matching.
	ResolveImportAware() (resolved int, err error)

	// ResolveRelativeImports resolves **relative-path imports** (Python/Dart and similar languages).
	// Scenario: Python relative paths pyrel::<stem>, Dart relative URI placeholder nodes,
	// redirecting to match corresponding file-type nodes (e.g., Python matches <stem>.py or <stem>/__init__.py).
	// Parameter lang: specifies the language type; an empty string executes all supported language rules in sequence.
	ResolveRelativeImports(lang string) (resolved int, err error)

	// ResolveCrossRepo resolves **cross-repository** references.
	// Scenario: only one cross-repository node globally matches the current name.
	// Lower resolution accuracy than same-repo rules; after resolution, edges are marked as cross_repo = true.
	ResolveCrossRepo() (resolved int, err error)

	// ResolveUniqueNames resolves **globally unique names** (fallback rule).
	// Scenario: only one node in the entire graph has this name.
	// Lowest resolution accuracy, serving as the final fallback logic;
	// must run only after high-accuracy rules such as same-file, same-package, and import-aware have completed.
	ResolveUniqueNames() (resolved int, err error)

	// ResolveExternalCallStubs resolves **external call placeholder nodes**.
	// Purpose: supplements target node rows for all ext::* type edges,
	// equivalent to the Go layer's original SynthesizeExternalCalls logic.
	// After resolution, edges pointing to valid placeholder nodes are marked as ast_resolved (AST resolved).
	ResolveExternalCallStubs() (resolved int, err error)

	// ResolveAllBulk is the batch resolution entrypoint.
	// Executes all batch-processable rules in order of **resolution accuracy from high to low**,
	// returning the cumulative total of edges resolved by all rules.
	// Backend default implementations must chain all methods above in series;
	// external callers uniformly use this method as the sole resolver entrypoint.
	ResolveAllBulk() (totalResolved int, err error)
}

// BulkLoader is an optional interface that backends can implement as needed.
// This interface provides a high-throughput cold-load fast path, avoiding per-call query overhead.
// During the cold-start parsing phase, the indexer produces roughly 2000 fine-grained AddBatch write calls;
// if every AddBatch had to go through query parsing and cross-layer round-trips, per-call overhead would dominate total runtime.
// BulkLoader allows the indexer to call BeginBulkLoad at the start and FlushBulk at the end of the parsing loop:
// all AddBatch calls within the interval buffer data rows in memory first, then FlushBulk commits them uniformly using the backend's native bulk-write capability.
//
// Interface usage conventions:
//
//  1. BeginBulkLoad is allowed on **non-empty stores**.
//     The cold-start parsing phase typically opens bulk loading on an empty store; but subsequent flows (notably the contract processing phase,
//     which appends hundreds of contract nodes/edges after parsing) also re-enter the bulk interval on backends that already contain data.
//     FlushBulk performs native bulk commits via MERGE-on-primary-key,
//     so appending rows with the same IDs as existing data will not produce duplicates.
//
//  2. Within the BeginBulkLoad–FlushBulk interval, callers **may only use AddBatch for writes**.
//     Various read interfaces (GetNode, AllEdges, EdgesByKind, etc.) can only read persisted data already committed by the backend,
//     and generally cannot see in-memory buffered data that has not been flushed.
//     The resolver must not start running until FlushBulk has completed.
//
//  3. FlushBulk commits all data buffered since BeginBulkLoad began,
//     after which the backend reverts to normal single-row/single-batch write mode.
//     On execution failure, the final store state is defined by each backend individually.
//
//  4. Calling BeginBulkLoad twice in succession without an intervening FlushBulk,
//     or calling FlushBulk without a preceding BeginBulkLoad, constitutes a usage error;
//     the backend may panic to terminate execution.
//
// The in-memory *Graph does not implement this interface: its per-call performance is already optimal and needs no bulk optimization.
// Databases such as bbolt and SQLite also opt out: these components have already amortized per-call overhead internally
// through chunked transactions and prepared statements.
// This interface is designed as **opt-in**: the indexer uses a type assertion to determine whether the backend supports it,
// and automatically falls back to the original per-batch write logic if not, ensuring uniform behavior.
type BulkLoader interface {
	// BeginBulkLoad enables bulk-load mode, entering the memory-buffered write phase.
	BeginBulkLoad()
	// FlushBulk flushes and commits all buffered data, exiting bulk mode; returns an error on failure.
	FlushBulk() error
}

// SymbolHit represents a single full-text search result: containing the matched node ID,
// and the relevance score computed by the backend scorer (disk-based full-text search uses BM25 by default).
// A higher score indicates greater match relevance.
type SymbolHit struct {
	NodeID string  // Unique identifier of the matched node
	Score  float64 // Relevance score
}

// SymbolFTSItem is the single-entry payload for the BulkUpsertSymbolFTS batch full-text index update interface:
// it stores the node ID and the tokenized text content of that node.
// This struct is reusable: the indexer only needs to pre-allocate one slice,
// and the backend traversal does not need to create a wrapper object per element, reducing memory allocation overhead.
type SymbolFTSItem struct {
	NodeID string // Unique node identifier
	Tokens string // Tokenized text string
}

// SymbolSearcher is an optional interface that backends can implement as needed.
// This interface exposes the engine's native code-symbol full-text search capability.
// When the underlying storage implements this interface, the server-side symbol search path directly reuses the backend's full-text search (FTS),
// eliminating the need to build a separate in-process Bleve/BM25 index.
// For a VS Code-scale code repository, this saves approximately 100MB of heap memory,
// while keeping search latency within the same call domain as graph data queries.
//
// Interface usage conventions:
//
//  1. UpsertSymbolFTS: single-row write interface used in incremental indexing scenarios.
//     The storage layer chooses its own scheme for persisting tokenized text (auxiliary table, FTS column, built-in index, etc.).
//     Tokenization logic is uniformly generated by internal/search.tokenize,
//     ensuring that camelCase, underscore, path-separator, and other tokenization rules are fully consistent with the existing BM25 index corpus specification.
//
//  2. BulkUpsertSymbolFTS: cold-start batch fast path used during the indexer's shadow-switch commit phase.
//     Implementations **must** use the backend's native bulk capability,
//     avoiding per-row query-parsing overhead on repositories with 600k+ nodes.
//     The interface is idempotent by node ID: passing the same node data again overwrites it in place.
//
//     repoPrefix is the repository namespace identifier:
//     before writing new data, the storage only clears old data belonging to the current prefix,
//     ensuring that when multiple repositories share the same storage, their FTS corpora do not overwrite each other.
//     An empty prefix represents **single-repository mode**, which clears all historical data (backward-compatible with legacy logic).
//
//  3. BuildSymbolIndex: post-parsing index finalization/build operation.
//     If the backend's full-text index supports auto-update on write, this interface performs a no-op call only at cold start;
//     if the backend requires manual index triggering, the core index generation work is done here.
//     The interface is idempotent and can be called repeatedly.
//
//  4. SearchSymbols: executes symbol search, returning results sorted by score in descending order.
//     The input is the user's raw query string; the backend must use tokenization logic identical to that used for indexing
//     (typically by calling internal/search.tokenize before executing the search).
//
// 5. Resource release: lifecycle is managed uniformly by graph.Store.Close; this interface does not provide a separate destroy method.
type SymbolSearcher interface {
	// UpsertSymbolFTS updates a single symbol's full-text index, used in incremental indexing scenarios.
	UpsertSymbolFTS(nodeID, tokens string) error

	// BulkUpsertSymbolFTS batch-updates symbol full-text indexes, dedicated to cold-start full indexing.
	BulkUpsertSymbolFTS(repoPrefix string, items []SymbolFTSItem) error

	// BuildSymbolIndex finalizes/optimizes the full-text index.
	BuildSymbolIndex() error

	// SearchSymbols executes a full-text symbol search, returning results sorted by relevance score in descending order.
	SearchSymbols(query string, limit int) ([]SymbolHit, error)
}

// SymbolBundle is a **reranking aggregate result package** returned from a single search round:
// containing the matched node, BM25 relevance score, and the in-edge/out-edge data required by the reranking path.
// If the backend can assemble this complete data in a single engine round-trip, it can implement the SymbolBundleSearcher interface;
// when the backend does not support it, the caller automatically falls back to: SymbolSearcher search + node lookup by ID + batch in/out-edge fetch.
//
// In multi-round fetch (primary search + result expansion) scenarios, the same node may appear in multiple result packages.
// The caller deduplicates by node ID, simplifying the single-return data structure;
// the engine side may also merge multi-round results into a unified reranking candidate set to avoid redundant edge fetches—
// repeatedly appearing nodes already carry complete edge information.
type SymbolBundle struct {
	Node     *basetypes.Node   // Complete data of the matched node
	Score    float64           // BM25 relevance score
	InEdges  []*basetypes.Edge // All incoming edges of the node
	OutEdges []*basetypes.Edge // All outgoing edges of the node
}

// SymbolBundleSearcher is an optional interface that backends can implement as needed.
// Purpose: merges what were originally three separate cgo cross-language calls in the symbol search hot path
// (full-text search + node lookup by ID + batch in/out-edge fetch for reranking)
// into a **single backend aggregate call**, dramatically reducing interaction overhead.
//
// Internal execution logic:
// 1. Full-text search yields a (node ID, score) list
// 2. Based on the same batch of IDs, bulk-load nodes, bulk-fetch in-edges, and bulk-fetch out-edges in one pass
// 3. Assemble into a complete SymbolBundle result and return
//
// Backends that do not implement this interface still provide search capability via the original SymbolSearcher;
// the caller automatically falls back to step-by-step calls, bearing the overhead of multiple cgo round-trips.
// This interface performs **read-only queries** only; writes still uniformly use
// UpsertSymbolFTS / BulkUpsertSymbolFTS from SymbolSearcher.
type SymbolBundleSearcher interface {
	// SearchSymbolBundles performs an aggregate search: a single call returns a complete result package with nodes, scores, and full in/out-edges.
	SearchSymbolBundles(query string, limit int) ([]SymbolBundle, error)
}

// VectorItem is the single-entry data carrier for the BulkUpsertEmbeddings batch vector-write interface:
// containing a node ID and its corresponding vector data. The vector length must match the vector dimension declared by BuildVectorIndex;
// backends that use fixed-length vector fields will reject writes with mismatched dimensions.
type VectorItem struct {
	NodeID string    // Unique node identifier
	Vec    []float32 // Vector array
}

// VectorHit is a single approximate-nearest-neighbor (ANN) search result:
// matched node ID + the distance between that node's vector and the query vector (backends use cosine distance by default).
// A smaller distance indicates higher vector similarity.
// If the caller needs a similarity score in the [0,1] range, cosine similarity can be converted via the formula 1 - distance.
type VectorHit struct {
	NodeID   string  // Matched node ID
	Distance float64 // Vector distance
}

// VectorSearcher is an optional interface that backends can implement as needed.
// This interface exposes the engine's native HNSW vector index capability for code-symbol vector search.
// When the underlying storage implements this interface, the server-side semantic search path directly reuses the backend's native ANN index,
// eliminating the need to maintain a separate in-process HNSW vector index, significantly reducing heap memory.
// For a VS Code-scale repository: 384-dimensional vectors across 663k symbols, saving approximately 1GB of memory.
//
// Greater advantage: vector neighbor queries and graph traversals can be combined into a single server-side round-trip call.
// For example: first retrieve similar symbols via vector search, then directly query their callers, scope to a repository, and filter out test code—
// the entire pipeline is chained together inside the engine.
//
// The original in-process HNSW approach required 3 round-trips:
// vector search → resolve node IDs → query graph data → Go-layer filtering;
// with VectorSearcher, this is consolidated into a single engine-internal pipeline with just one call.
//
// Interface usage conventions:
//
//  1. UpsertEmbedding: single-row vector write interface, used for incremental indexing.
//     When a single file's vectors change, update the corresponding node vectors one at a time.
//
//  2. BulkUpsertEmbeddings: batch fast path for cold-start full indexing,
//     used during the indexer's vector generation phase. Implementations must enable the backend's native bulk capability,
//     avoiding per-row parsing overhead on vector datasets of 600k+ entries.
//     The interface is idempotent by node ID: writing the same node again overwrites data in place.
//
//  3. BuildVectorIndex: after bulk-importing vector data, builds and persists the HNSW index.
//     The dim parameter declares the vector dimension; backends using fixed-length fields lazily create the storage schema on first call.
//     Idempotent when dimensions match: can be called repeatedly.
//
//  4. SimilarTo: executes approximate-nearest-neighbor (ANN) search.
//     Input a query vector; returns Top-N results sorted by distance ascending.
//
//  5. GetEmbeddings: batch-reads raw vector data for specified node IDs.
//     This interface does not score or sort; it returns only the raw vectors,
//     for the upper-layer reranking/precision stage to recompute exact cosine similarity.
//     Nodes with no vector data will not appear in the returned map (no error is returned);
//     an empty input slice returns an empty map directly.
//
// 6. Resource release: managed uniformly by the top-level graph.Store.Close; this interface does not provide a separate destroy method.
type VectorSearcher interface {
	// UpsertEmbedding updates a single node vector, used in incremental scenarios.
	UpsertEmbedding(nodeID string, vec []float32) error

	// BulkUpsertEmbeddings batch-writes vectors, dedicated to cold-start full import.
	BulkUpsertEmbeddings(items []VectorItem) error

	// BuildVectorIndex builds/initializes the HNSW vector index with the specified vector dimension.
	BuildVectorIndex(dims int) error

	// SimilarTo performs vector similarity search, returning results sorted by distance ascending.
	SimilarTo(vec []float32, limit int) ([]VectorHit, error)

	// GetEmbeddings batch-reads raw vector data, returning an ID-to-vector map.
	GetEmbeddings(ids []string) map[string][]float32
}

// PageRankOpts tunes PageRank computation parameters. A zero value means use the backend default—
// only set fields when you truly need to override, so the backend can use its own parallel-optimized defaults
// without the caller having to guess constant configuration.
//
// NodeKinds / EdgeKinds constrain the **projected subgraph** on which the algorithm runs.
// A nil/empty value means "all types"—the algorithm executes on the full graph.
// Non-empty filter conditions are converted to projected-graph predicates (e.g., n.kind = "function").
type PageRankOpts struct {
	NodeKinds     []basetypes.NodeKind // Node types participating in the computation
	EdgeKinds     []basetypes.EdgeKind // Edge types participating in the computation
	DampingFactor float64              // Damping factor (probability the random walk continues jumping; common default 0.85)
	MaxIterations int                  // Maximum number of iterations
	Tolerance     float64              // Convergence tolerance (iteration stop condition)
	Limit         int                  // Limit on the number of results returned; 0 = return all sorted nodes
}

// PageRankHit is a single PageRank output result: node ID + its rank score.
// Results are returned sorted by score in **descending** order.
type PageRankHit struct {
	NodeID string  // Unique node identifier
	Rank   float64 // PageRank score
}

// PageRanker is an optional interface that backends can implement as needed, exposing the engine's native PageRank centrality computation.
// When the storage implements this interface, the server-side hotspot/authority ranking path uses the backend's parallel implementation
// rather than computing degree centrality in-process.
//
// Engine-native PageRank differs fundamentally from degree-based hotspot analyzers:
// random-walk authority weights identify **rare but high-impact** nodes, whereas degree counting ignores such nodes
// (e.g., a low-in-degree API called by all business layers will rank higher than a high-in-degree test utility function).
//
// Interface conventions:
//
//   - PageRank executes on a **projected subgraph** and returns results sorted by rank descending.
//     The projected graph is created and destroyed per call—the caller need not manage the PROJECT_GRAPH lifecycle directly.
//
//   - Scores are normalized so the full-graph sum equals 1.
//     Callers should focus on **relative ordering**, not absolute score values.
//
//   - Resource release is managed uniformly by graph.Store.Close.
type PageRanker interface {
	PageRank(opts PageRankOpts) ([]PageRankHit, error)
}

// BundleFingerprintSink is an optional interface that backends can implement as needed.
// Used to receive the **authoritative package-level content fingerprint map**, managing invalidation of SearchSymbolBundles result caches.
// After each analysis flow completes, the server generates the latest fingerprints based on current live graph data and dispatches them via this interface.
// Upon receiving fingerprints, the backend proactively evicts cached results whose package fingerprints have changed, retaining unchanged caches for continued use.
// Backends that have no result-bundle caching capability need not implement this interface;
// the server uses a type assertion to check whether the interface exists, and simply no-ops if unimplemented.
//
// The input fps is keyed by package identifier: the directory path where the code package resides.
// In multi-repository scenarios, it carries the repo prefix (consistent with the node file-path rules in storage).
// Fingerprint computation **must incorporate graph edge information**: fusing all nodes under the current package and all edges connected to those nodes.
// Any change to cross-file associated edges triggers invalidation of the corresponding result-bundle cache.
type BundleFingerprintSink interface {
	// SetBundleFingerprints sets the package fingerprint map, driving expiration/eviction of symbol aggregate result caches.
	SetBundleFingerprints(fps map[string]uint64)
}

// CommunityOpts configures parameters for the Louvain community-detection algorithm on a projected subgraph.
// When fields use zero values, backend defaults are applied automatically (max phases=20, max iterations=20).
// NodeKinds and EdgeKinds filter the generated projected subgraph; empty filter conditions execute computation on the full graph.
type CommunityOpts struct {
	NodeKinds     []basetypes.NodeKind // Node types participating in the computation
	EdgeKinds     []basetypes.EdgeKind // Edge types participating in the computation
	MaxPhases     int                  // Maximum number of algorithm phases
	MaxIterations int                  // Maximum iterations per phase
}

// CommunityHit is a single Louvain community-detection result: node ID + the community ID assigned by the algorithm.
// Nodes sharing the same CommunityID belong to the same community; this value serves only as an identifier,
// and there is no guarantee that result IDs remain consistent across multiple runs.
type CommunityHit struct {
	NodeID      string // Unique node identifier
	CommunityID int64  // Community ID/label
}

// CommunityDetector is an optional interface that backends can implement as needed, exposing the engine's native
// Louvain community-detection capability. When the storage implements this interface, the server-side analysis module
// other.DetectCommunitiesLouvain delegates graph-partitioning logic to the backend,
// while retaining all existing post-processing flows (label disambiguation, hub-node identification, cohesion scoring, parent assignment, etc.).
//
// Interface conventions:
//
//  1. The Louvain algorithm runs on the specified projected subgraph, returning community-membership results for each node.
//     The projected subgraph is temporarily created per call and automatically destroyed afterward.
//
//  2. The native backend implementation **treats edges as undirected**: even if the original projected edge table is directed,
//     modularity scores are computed on an undirected graph. If the business need requires **directed-graph modularity**,
//     use the in-process fallback.
//
// 3. Resource release is managed uniformly by graph.Store.Close; this interface does not provide a separate destroy method.
type CommunityDetector interface {
	Louvain(opts CommunityOpts) ([]CommunityHit, error)
}

// ComponentOpts configures connected-component computation parameters; the algorithm executes on a projected subgraph.
// When fields use zero values, backend defaults are applied (max iterations = 100).
// NodeKinds and EdgeKinds filter nodes and edges to constrain the computation scope.
type ComponentOpts struct {
	NodeKinds     []basetypes.NodeKind // Node-type filter for participation in the computation
	EdgeKinds     []basetypes.EdgeKind // Edge-type filter for participation in the computation
	MaxIterations int                  // Maximum number of algorithm iterations
}

// ComponentHit is a single connected-component result: node ID + the component ID assigned by the algorithm.
// Nodes with the same ID belong to the same connected component; this ID serves only as a temporary identifier with no fixed meaning.
type ComponentHit struct {
	NodeID      string // Unique node identifier
	ComponentID int64  // Connected-component ID
}

// ComponentFinder is an optional interface that backends can implement as needed, providing the engine's native
// weakly-connected and strongly-connected component computation capabilities.
// Split into two methods, corresponding to two distinct business scenarios:
//
//  1. WeaklyConnectedComponents: ignores edge direction, computing on an undirected graph.
//     Nodes that can reach each other (regardless of direction) are grouped into the same component.
//     Commonly used for diagnostics: determining whether a symbol belongs to the code's core connected cluster.
//
//  2. StronglyConnectedComponents: strictly follows edge direction.
//     Only nodes that are **mutually reachable** are partitioned into the same component.
//     In a call graph, non-trivial strongly-connected components (node count > 1) represent **recursive cycles / circular dependency loops**.
//
// After a backend implements this interface, server-side connectivity diagnostics and circular-dependency detection
// (analyze kind=wcc / analyze kind=scc) use the backend's native logic;
// if unimplemented, it automatically falls back to the in-process analysis algorithm.
type ComponentFinder interface {
	// WeaklyConnectedComponents computes weakly-connected components.
	WeaklyConnectedComponents(opts ComponentOpts) ([]ComponentHit, error)
	// StronglyConnectedComponents computes strongly-connected components.
	StronglyConnectedComponents(opts ComponentOpts) ([]ComponentHit, error)
}

// KCoreOpts configures k-core decomposition computation.
// NodeKinds and EdgeKinds filter the generated projected subgraph to constrain the computation scope.
// The algorithm itself has no additional runtime parameters; by default it performs a full decomposition, and every node receives a corresponding k-degree value.
type KCoreOpts struct {
	NodeKinds []basetypes.NodeKind // Node-type filter for participation in the computation
	EdgeKinds []basetypes.EdgeKind // Edge-type filter for participation in the computation
}

// KCoreHit is a single k-core decomposition result: node ID + the maximum k value for that node.
// Computation rule: after repeatedly pruning nodes with degree less than k, the largest k for which the node survives is its k-degree.
// K-degree represents a node's position in the core hierarchy: a higher value means the node lies in the graph's most densely connected central region.
type KCoreHit struct {
	NodeID  string // Unique node identifier
	KDegree int64  // Node k-degree value
}

// KCorer is an optional interface that backends can implement as needed, providing the engine's native k-core decomposition capability.
// After storage implements this interface, the server-side `analyze kind=kcore` analysis path is delegated to the backend;
// if unimplemented, it automatically falls back to the in-process other.ComputeKCore.
//
// K-cores are used to mine the densest subgraphs in a graph:
// a graph's k-core is the largest subgraph in which every internal node has at least k neighbors.
// A node's k-degree is the highest k-core level to which the node can belong.
// Typical use cases: locating multi-level core hubs, and identifying the underlying infrastructure code that all code depends on.
type KCorer interface {
	// KCoreDecomposition performs k-core decomposition, returning all nodes and their k-degree results.
	KCoreDecomposition(opts KCoreOpts) ([]KCoreHit, error)
}

// DeadCodeCandidator is an optional interface that backends can implement as needed, used to compute dead-code candidate sets on the server side.
// Go's native default implementation: other.FindDeadCode bulk-loads all nodes + batch in-edge maps,
// then completes filtering in the Go layer; for disk-backed storage, a single call must process approximately 1.3 million edge records.
// Backends implementing this interface can execute the "no corresponding incoming edge" filter logic directly inside the query engine,
// ultimately returning only hundreds of genuine dead-code candidate nodes, completely eliminating the "bulk-load then loop-filter" overhead.
//
// Configuration parameters remain consistent with the upper-layer other.FindDeadCodeOptions, ensuring interface semantic alignment.
// The backend only handles rules it can efficiently support: node types, and per-node-type incoming-edge whitelists.
// File paths, build tags, and general naming exclusion rules remain processed in the Go layer,
// as such logic relies on string parsing, which backends execute less efficiently.
type DeadCodeCandidator interface {
	// DeadCodeCandidates filters qualifying dead-code candidate nodes:
	// nodes belong to specified allowed types and have **no valid incoming edges under the corresponding rules**.
	// The input allowedInEdgeKinds is keyed by node type, binding the allowed incoming-edge whitelist for that node type;
	// the backend matches each rule row by row.
	// If a node type's incoming-edge whitelist is empty: it means **any incoming edge is treated as a valid reference**.
	DeadCodeCandidates(
		allowedNodeKinds []basetypes.NodeKind,
		allowedInEdgeKinds map[basetypes.NodeKind][]basetypes.EdgeKind,
	) []*basetypes.Node
}

// IfaceImplementsRow is the per-row data carrier returned by IfaceImplementsScanner.
// Each record corresponds to one EdgeImplements implementation-relationship edge:
// the edge's target node is an interface type (KindInterface), and that interface node carries Meta[basetypes.MetaMethods] method metadata.
// TypeID: the concrete type implementing the interface (edge source node)
// IfaceID: the interface being implemented (edge target node)
// IfaceMeta: the parsed metadata dictionary of the interface node, from which the upper layer reads the methods list.
// The server automatically filters out interface nodes without metadata and does not return corresponding records.
type IfaceImplementsRow struct {
	TypeID    string         // Implementing class/type node ID
	IfaceID   string         // Interface node ID
	IfaceMeta map[string]any // Interface metadata (includes method list)
}

// IfaceImplementsScanner is an interface for batch-querying the complete "type implements interface" dataset,
// outputting (type ID, interface ID, interface metadata) composite records.
// It only filters qualifying EdgeImplements edges: targeting interface nodes that carry methods metadata.
// Primarily used by dead-code analysis (other.FindDeadCode):
// determination logic: as long as a type implements an interface, even if the interface's methods have no direct calls, those methods are considered live code and not marked as dead.
//
// The backend internally assembles the data through a single join query;
// a native Go implementation would require first bulk-loading all interface nodes, then querying implementation edges individually, incurring greater multi-round query overhead.
//
// This interface is optional: when a backend does not implement it, dead-code analysis automatically falls back to the Go-native scanning logic.
type IfaceImplementsScanner interface {
	// IfaceImplementsRows returns all type-interface implementation relationship records in batch.
	IfaceImplementsRows() []IfaceImplementsRow
}

// NodeDegreeRow is a single result row returned by NodeDegreeAggregator.
// InCount: total incoming edges of **all types** for this node
// OutCount: total outgoing edges of **all types** for this node
// UsageInCount: only counts business-usage incoming edges (calls, references, instantiations, implementations, inheritance, reads/writes, tests, etc.)
// Reason for splitting into three counters: connectivity health analysis needs both full edge totals (to identify isolated nodes and leaf nodes)
// and business-reference edge counts (to classify zero-edge nodes on the server side).
// Returning all three counters in one result row avoids an extra cgo cross-layer call per node.
type NodeDegreeRow struct {
	NodeID       string // Unique node identifier
	InCount      int    // Total incoming edges of all types
	OutCount     int    // Total outgoing edges of all types
	UsageInCount int    // Business-reference incoming edge count
}

// NodeDegreeAggregator is an optional interface that backends can implement as needed.
// Used to uniformly compute three counters per node on the server side: incoming edges, outgoing edges, and business-reference incoming edges.
// Original logic: other.GraphConnectivity connectivity analysis had to call
// g.GetInEdges, g.GetOutEdges, and graph.ClassifyZeroEdge in sequence;
// in disk-storage scenarios, this fully loaded edge data three times per node, incurring extreme overhead.
// After optimization: a single round-trip retrieves all three counters, allowing the analysis module to directly classify
// isolated nodes, leaf nodes, source-only nodes, target-only nodes, and link-break types,
// without ever loading raw edge structs.
//
// The input usageKinds must remain consistent with graph.usageEdgeKinds (the edge-type set on which zero-edge determination depends).
// If usageKinds is empty, UsageInCount always returns 0;
// when passed an empty node-ID slice, the interface returns nil directly.
//
// This interface is optional: when a backend does not implement it, connectivity analysis automatically falls back to the original per-node in-edge/out-edge query logic.
type NodeDegreeAggregator interface {
	// NodeDegreeCounts batch-computes edge counters for the specified node set.
	NodeDegreeCounts(ids []string, usageKinds []basetypes.EdgeKind) []NodeDegreeRow
}

// NodeFanRow is a single statistics result returned by NodeFanAggregator.
// FanIn: count of incoming edges within the specified edge-type set (in-degree)
// FanOut: count of outgoing edges within the specified edge-type set (out-degree)
// Callers can customize both edge-type rules, allowing the interface to serve hotspot analysis, health scoring, and other analysis scenarios simultaneously.
type NodeFanRow struct {
	NodeID string // Unique node identifier
	FanIn  int    // Total incoming edges of custom types (in-degree)
	FanOut int    // Total outgoing edges of custom types (out-degree)
}

// NodeFanAggregator is an optional interface that backends can implement as needed.
// Used to batch-compute in-degree and out-degree per node on the server side, filtered by specified edge types.
// Primarily serves hotspot analysis and health-scoring modules, replacing the old logic that bulk-loaded all edges.
// For a gortex workspace, the original approach loaded approximately 500k edges per call, the primary time sink for disk-backed storage.
//
// Additional note: cross-node association computations for call/reference edges still use the EdgesByKind interface for streaming reads,
// which does not load the full edge set at once.
//
// Rule conventions:
// 1. Passing an empty node-ID list returns nil directly;
// 2. When the incoming/outgoing edge-type list is empty, the corresponding counter always returns 0;
// 3. The order of returned results is not guaranteed.
//
// This interface is optional: when a backend does not implement it, the analysis module automatically falls back to the original full-edge-set traversal approach.
type NodeFanAggregator interface {
	// NodeFanCounts batch-computes custom-type in-degree and out-degree for specified nodes.
	NodeFanCounts(ids []string, fanInKinds []basetypes.EdgeKind, fanOutKinds []basetypes.EdgeKind) []NodeFanRow
}

// FileImporterRow is a single result row returned by the FileImporters interface.
// FromFile: the file path that initiated the import (the core result the caller needs)
// FromID / FromName / FromKind: describe the source node of this import-relationship edge,
// satisfying the caller's additional query needs beyond the file list.
type FileImporterRow struct {
	FromFile string             // Importing file path
	FromID   string             // Importing node ID
	FromName string             // Importing node name
	FromKind basetypes.NodeKind // Importing node type
}

// FileImporters is an optional interface that backends can implement as needed.
// Used for fast queries: **which files import a given file**.
// Optimization: a single backend round-trip retrieves the result, replacing the Go-layer logic that traversed all edges.
//
// Original problem: the reference-detection tool check_references frequently called AllEdges to bulk-load edge data;
// for a gortex workspace, a single call loaded approximately 286k edges;
// it then queried source and target nodes per edge, producing thousands of cross-layer round-trips per detection, with extremely poor performance.
// After implementing this interface, the query engine performs association matching internally, returning only qualifying records.
//
// Matching rules remain consistent with the original logic:
// An import-relationship edge (EdgeImports) matches when:
// 1. The edge's target-node file path equals the query path;
// 2. Or the edge's target-node ID equals the query path (a dedicated rule the indexer uses for file-level import binding).
//
// Same-file deduplication logic remains in the Go upper layer; the backend only streams raw candidate data.
//
// This interface is optional: when a backend does not implement it, reference-detection logic automatically falls back to the original full-edge traversal approach.
type FileImporters interface {
	// FileImporters batch-queries all files that import the given file and their corresponding node information.
	FileImporters(filePath string) []FileImporterRow
}

// InEdgeCounter is an optional interface that backends can implement as needed.
// Used in a single backend round-trip to batch-count **incoming edges per target node** under specified edge types.
// Fallback: the Go layer traverses the full AllEdges dataset; disk-backed storage loads all edges at once
// (~286k for a gortex workspace), then groups and counts by target node.
// Optimization: the backend filters by edge type and performs grouping aggregation internally, returning only per-node counts,
// dramatically reducing transmitted data volume while avoiding the Go-side memory overhead of per-row object creation.
//
// Primarily used in untested-symbol query scenarios to count call/reference incoming edges and produce hotness rankings.
// Returns a map: keys are node IDs, values are the total matching incoming edge count.
// Nodes with no matching incoming edges do not appear in the result; callers reading missing keys get zero by default.
//
// Optional capability: when a backend does not implement it, automatically falls back to the full-edge traversal and grouping logic.
type InEdgeCounter interface {
	// InEdgeCountsByKind batch-counts incoming edges for all nodes under the specified edge types.
	InEdgeCountsByKind(kinds []basetypes.EdgeKind) map[string]int
}

// NodesInFilesByKindFinder is an optional interface that backends can implement as needed.
// Used for a single backend query: finding **all nodes of specified types within a given file list**.
// Fallback: the Go layer calls AllNodes to load the full node table, then filters row by row;
// disk-backed storage fetches the entire node table on every call.
// Optimization: the backend filters directly by file path and node type, returning only matching results.
//
// Primarily used in declaration-lookup scenarios: given a small set of file paths from triple matching,
// quickly builds a per-file wrapping-symbol index.
// The original gortex-workspace logic loaded approximately 70k full nodes, ultimately keeping only a few hundred valid records.
//
// If either the input file list or node-type list is empty, returns nil directly without scanning the full graph.
//
// Optional capability: when a backend does not implement it, automatically falls back to full-node traversal filtering.
type NodesInFilesByKindFinder interface {
	// NodesInFilesByKind queries the node set matching the given file paths and node types.
	NodesInFilesByKind(files []string, kinds []basetypes.NodeKind) []*basetypes.Node
}

// FileMtimeWriter is an optional interface that backends can implement as needed.
// Used to persist each file's last-modified time for the indexer to decide whether incremental re-indexing is required.
// After migrating this state data from the server's local gob+gzip snapshot to the unified backend storage,
// service hot-restarts can read directly from the same backend that holds the graph data, eliminating the need for a second independent store
// and ensuring data consistency.
//
// repoPrefix: the repository identifier prefix corresponding to the indexer;
// mtimes: a map keyed by **repository-relative file path** with file modification timestamps as values,
// consistent with the indexer's in-memory fileMtimes structure.
// Passing empty data performs no operation; an empty repoPrefix is allowed in single-repository deployments.
type FileMtimeWriter interface {
	// BulkSetFileMtimes batch-writes file modification times.
	BulkSetFileMtimes(repoPrefix string, mtimes map[string]int64) error
}

// FileMtimeReader is the read counterpart to FileMtimeWriter.
// Reads all persisted file modification times for the given repository prefix, returning a fresh map;
// returns nil when no data exists.
// During service warm-up, this interface loads timing data and initializes the repository context,
// replacing the original gob-snapshot read logic.
type FileMtimeReader interface {
	// LoadFileMtimes loads all file modification times for the specified repository.
	LoadFileMtimes(repoPrefix string) map[string]int64
}

// FileMtimeReplacer is an optional interface: fully replaces a repository's file-modification-time set.
// It first clears historical old data under the repository prefix, then writes the new complete set, automatically removing records for deleted files.
// The full-indexing flow calls this interface to clean up residual data from files deleted after the previous indexing round.
//
// If a backend only implements the incremental-write interface FileMtimeWriter, records for deleted files remain as residue;
// on hot-restart, the indexer validation treats these residues as "ghost deletions", repeatedly triggering full re-scans that never converge.
// Passing empty data performs no operation; **using an empty snapshot to clear an entire repository's time records is forbidden**.
type FileMtimeReplacer interface {
	// ReplaceFileMtimes fully replaces the file modification times for the specified repository (automatically cleans up stale old data).
	ReplaceFileMtimes(repoPrefix string, mtimes map[string]int64) error
}

// FileMtimeDeleter is an optional interface: precisely deletes single or multiple file-time records by file path.
// During incremental indexing and file-watching flows, this interface is called when local files are deleted,
// keeping persisted data in sync with the current live graph data; it complements FileMtimeReplacer at single-file granularity.
// Passing an empty path list performs no operation.
type FileMtimeDeleter interface {
	// DeleteFileMtimes batch-deletes modification-time records for the specified files.
	DeleteFileMtimes(repoPrefix string, paths []string) error
}

// EdgePersister is an optional interface that backends can implement as needed.
// Used to persist the mutable attribute fields of **existing edges** in the graph: confidence, confidence label, origin, tier, and metadata.
// Edges are uniquely located by their full logical primary key: source node, target node, edge type, file path, and line number.
//
// In-memory backends do not need this interface: queries return raw edge pointer objects, and in-place field modifications are automatically persisted.
// Disk-backed backends return independent data copies: if only the copy's attributes are modified and SetEdgeProvenance is called,
// only the origin and tier are written; other field updates are lost.
// This method is called when confirming edge attributes end-to-end, ensuring data updates land on all backends.
// If no matching edge record is found, no operation is performed.
type EdgePersister interface {
	// PersistEdgeAttributes persists all mutable attributes of a single edge.
	PersistEdgeAttributes(e *basetypes.Edge)
}

// EdgesByKindsScanner is an optional interface that backends can implement as needed.
// Streams the full data of **multiple specified edge types** in a single backend round-trip.
// Fallback: the Go layer loads all edges then filters; disk-backed storage loads the entire edge table (~286k for a gortex workspace),
// while most path analyses need only a few edge types, making full-table scans a severe waste of resources.
//
// The existing single-type EdgesByKind query requires multiple calls; this interface supports multi-type batch queries,
// with the backend filtering in one pass via an IN clause, reducing repeated request and parsing overhead.
// When passed a single edge type, behavior is identical to the original single-type interface, requiring no extra branching by callers.
//
// Rule constraints:
// 1. An empty edge-type list returns empty results directly; full-table scans are forbidden;
// 2. Supports early stream termination: once the consumer stops iteration, the backend must stop data output synchronously.
//
// Optional capability: when unimplemented, falls back to looping over the single-type edge query interface.
type EdgesByKindsScanner interface {
	// EdgesByKinds streams edge data filtered by multiple edge types.
	EdgesByKinds(kinds []basetypes.EdgeKind) iter.Seq[*basetypes.Edge]
}

// NodesByKindsScanner is an optional interface that backends can implement as needed.
// Batch-queries **multiple specified node types** in a single backend round-trip.
// Replaces the original logic: bulk-loading all nodes, then filtering by type in the Go layer.
// Metadata-analysis scenarios such as todos, stale code, ownership, and coverage often need only 1–2 node types,
// yet the original approach loaded the full node table (~70k for a gortex workspace) every time, with poor efficiency.
//
// Design rationale: unlike looping over single-type node queries,
// where each call issues a fresh query and rebuilds the parser, multi-type queries merge into a single IN-clause query,
// returning combined results directly and reducing round-trips and parsing overhead.
// Internal automatic deduplication: duplicate node types in the input do not trigger repeated queries, matching in-memory behavior.
//
// Rule constraint: an empty node-type list returns nil directly without accessing backend storage.
//
// Optional capability: when unimplemented, falls back to full-node traversal filtering logic.
type NodesByKindsScanner interface {
	// NodesByKinds batch-queries node data filtered by multiple node types.
	NodesByKinds(kinds []basetypes.NodeKind) []*basetypes.Node
}

// EdgeAdjacencyForKinds is an optional interface that backends can implement as needed.
// Streams edge source/target node-ID pairs that satisfy dual filter conditions:
// the edge type belongs to a specified set, and both the edge's source and target nodes also belong to a specified node-type set.
//
// Original implementation: first query multiple edge types, then filter node types in the Go layer.
// Disk-backed storage loads over a dozen string fields per edge (~286k edges for a gortex workspace),
// but centrality, betweenness, and similar computations need only "source node ID + target node ID"; most fields are redundant transmission.
// Optimization: the backend performs multi-condition join filtering internally, projecting only two columns of IDs,
// returning neither cross-type invalid edges nor superfluous fields.
//
// Constraint rules:
// 1. If either the edge-type list or the node-type list is empty, returns empty directly; full-table scans are forbidden;
// 2. Supports early stream termination: once the consumer stops iteration, the backend must stop output synchronously.
//
// Optional capability: when unimplemented, automatically falls back to EdgesByKinds query + upper-layer filtering logic.
type EdgeAdjacencyForKinds interface {
	EdgeAdjacencyForKinds(edgeKinds []basetypes.EdgeKind, nodeKinds []basetypes.NodeKind) iter.Seq[[2]string]
}

// ExternalCallCandidates is an optional, dedicated sink interface for external-call candidate edges.
// ExternalCallCandidateEdges returns only two categories of call/reference edges:
// 1. Targets that are unindexed external-package terminal nodes (third-party dependencies, standard libraries, external components, including standard-library nodes with repo prefixes);
// 2. Pre-generated canonical external-type nodes.
// All of the above are target data for the external-call synthesis logic.
//
// Disk-backed storage uses wildcard matching + local indexes to filter data directly,
// avoiding full serialization of all call edges followed by prefix filtering in the Go layer.
// Even when the underlying scan is a full table scan, it still saves object serialization and memory allocation overhead on large graphs.
//
// Optional capability: when a backend does not implement it, falls back to querying edges by type + upper-layer prefix filtering;
// in-memory storage has no serialization overhead, so the fallback has minimal performance impact.
type ExternalCallCandidates interface {
	ExternalCallCandidateEdges() []*basetypes.Edge
}

// CommunityCrossingsByKind is an optional interface that backends can implement as needed.
// Given an edge-type set and a node-to-community map, counts cross-community edges grouped by **source node**.
// Cross-community edge definition: an edge whose source and target nodes belong to different communities. Results are keyed by source node ID with cross-edge counts as values.
//
// Original logic: the hotspot analysis module traversed the specified edge types twice, counting cross-community edges in the Go layer.
// A gortex workspace loaded approximately 286k full edge records (each with over a dozen fields), ultimately yielding only ~1k aggregate results—an extreme waste of resources.
// Optimization: the backend returns only the minimal "source ID, target ID" fields, while community comparison stays in the Go layer
// (because community membership is not a native node attribute and cannot be resolved in the storage layer).
//
// Constraint rules:
// 1. If either the edge-type list or the node-to-community map is empty, returns nil directly;
// 2. Only source nodes with counts greater than 0 are retained; zero-count records must be filtered; callers can test key existence directly.
//
// Optional capability: when unimplemented, falls back to iterating EdgesByKind and counting in the upper layer.
type CommunityCrossingsByKind interface {
	CommunityCrossingsByKind(kinds []basetypes.EdgeKind, nodeToComm map[string]string) map[string]int
}

// NodeIDsByKinds is an optional interface that backends can implement as needed.
// Returns only the **ID list** of nodes of specified types, replacing the old logic that required full node objects.
// Application scenarios: betweenness, hotspot, and similar ranking computations that only need to iterate node IDs.
// The original approach transferred entire node records (over a dozen string fields) via cgo; this interface projects fields,
// dramatically reducing cross-layer memory allocation and lowering overhead by an order of magnitude.
//
// Constraint rules:
// 1. An empty node-type list returns nil directly without accessing storage;
// 2. When duplicate node types are input, the backend deduplicates automatically, producing no duplicate IDs in the output.
//
// Optional capability: when unimplemented, falls back to using NodesByKinds and extracting IDs.
type NodeIDsByKinds interface {
	NodeIDsByKinds(kinds []basetypes.NodeKind) []string
}

// EdgeKindCounter is an optional interface that backends can implement as needed.
// The storage layer performs edge-type grouping counts, returning an "edge type → total occurrence" map.
// Used for anomalous-connection analysis to quickly filter **rare edge types** (edges whose share falls below a threshold).
// Original approach: bulk-loaded 286k edges then grouped and counted; after optimization returns only ~30 category-count results.
//
// Constraint rule: when the graph has no edge data, returns nil or an empty map; callers must uniformly treat this as "no rare edges".
//
// Optional capability: when unimplemented, falls back to full AllEdges traversal and grouping statistics.
type EdgeKindCounter interface {
	EdgeKindCounts() map[basetypes.EdgeKind]int
}

// CrossRepoEdgeRow is a single result row returned by the cross-repository edge aggregation query.
// Kind: the edge type corresponding to the cross-repository relationship, returned as-is
// FromRepo: the repository prefix of the source node
// ToRepo: the repository prefix of the target node
// Count: the total number of edges under this (edge type, source repo, target repo) combination
type CrossRepoEdgeRow struct {
	Kind     basetypes.EdgeKind
	FromRepo string
	ToRepo   string
	Count    int
}

// CrossRepoEdgeAggregator is an optional interface that backends can implement as needed, returning cross-repository edge statistics grouped by rule.
// This interface serves the architecture analysis module for cross-repository data aggregation.
// Original implementation: traversed all edges in full, then queried source and target nodes per edge to obtain repository information;
// a gortex workspace loaded approximately 286k edges and produced thousands of node queries, ultimately yielding fewer than 100 cross-repository summary records—a severe waste of resources.
// Optimization: the backend performs grouping aggregation internally, returning only the grouped statistics.
//
// Cross-repository edges are defined by a fixed edge-type set from graph.BaseKindForCrossRepo;
// disk-backed storage must strictly filter using this type set, returning an empty list directly in single-repository scenarios; full-graph scans are forbidden.
//
// Optional capability: when a backend does not implement it, architecture analysis automatically falls back to the original full-edge-traversal + per-node-query logic.
type CrossRepoEdgeAggregator interface {
	CrossRepoEdgeCounts() []CrossRepoEdgeRow
}

// FileImportCountRow is a single result row returned by the file-import aggregation query.
// FilePath: the imported file path. If the import edge points directly to a file node, the target node ID is used as the path;
// Count: the total number of independent import-relationship edges pointing to this file.
type FileImportCountRow struct {
	FilePath string // Imported file path / file node ID
	Count    int    // Import count
}

// FileImportAggregator is an optional interface that backends can implement as needed.
// In a single backend request, counts the total number of times each target file is imported.
// This capability serves "most-imported files" analysis, and is called by features such as repository overviews and query recommendations.
//
// Original implementation: read all edges in full, then queried target nodes per edge to obtain file paths, finally grouping and counting by path.
// A gortex workspace loaded approximately 286k edges along with a large number of node queries, just to produce an import-ranking list.
// Optimization: the backend performs grouping aggregation internally, returning only each file's import count.
//
// Scope constraint rules:
// 1. When the input scope is non-empty, only counts import edges whose target node IDs are in the list (session/workspace scope limitation);
// 2. When scope is a non-empty slice, returns nil directly; full-graph scans are forbidden;
// 3. When scope is nil, no scope limitation is applied and all import edges are counted.
//
// Optional capability: when a backend does not implement it, automatically falls back to the original full-edge-traversal + upper-layer grouping statistics logic.
type FileImportAggregator interface {
	FileImportCounts(scope []string) []FileImportCountRow
}

// InDegreeForNodes is an optional interface that backends can implement as needed.
// In a single query, batch-counts the **total incoming edges** (regardless of edge type) for a specified node set.
// Distinguished from the global InEdgeCounter: this interface is scoped to the node range passed by the caller,
// and counts incoming edges of all types.
// Anomalous-connection analysis scenarios only need to count nodes within the current session scope; the old approach loaded the full edge dataset (~286k),
// with high resource consumption. This interface counts by the specified node range, avoiding full-table scans.
//
// Constraint rules:
// 1. An empty node-ID list returns nil directly; full-table scans are forbidden;
// 2. Nodes with zero incoming edges may be omitted from the result; callers reading missing keys get zero by default.
//
// Optional capability: when unimplemented, falls back to full-edge traversal and grouping statistics.
type InDegreeForNodes interface {
	InDegreeForNodes(ids []string) map[string]int
}

// ReachableForwardByKinds is an optional interface that backends can implement as needed.
// Based on specified seed nodes and edge types, performs a **forward transitive-closure query**:
// recursively finds all reachable nodes by following outgoing edges, returning all results in a single backend round-trip.
//
// Original fallback: the Go layer performed BFS level by level, querying outgoing edges per node.
// On large codebases, the traversal produced tens of thousands of cross-layer requests, with extremely poor performance.
// Primarily used for untested-symbol analysis: starting from functions/methods within test files,
// follows call/reference edges to find all code symbols covered by tests.
//
// Constraint rules:
//  1. An empty seed-node list returns nil directly;
//  2. An empty edge-type list means no paths can be traversed; returns the original seed-node set directly;
//  3. Returns a map: keys are all reachable node IDs (including the original seeds), values are always true,
//     matching the in-memory data structure so upper-layer logic needs no changes.
//
// Optional capability: when unimplemented, falls back to the original level-by-BFS + per-node-outgoing-edge-query logic.
type ReachableForwardByKinds interface {
	ReachableForwardByKinds(seeds []string, kinds []basetypes.EdgeKind) map[string]bool
}

// ThrowerErrorRow is an exception-thrower relationship aggregation result row.
// ThrowerID: the ID of the code node that throws the exception (source node of the EdgeThrows relationship)
// ErrorTargets: the set of all exception-type node IDs associated with this thrower via exception-throwing edges
// ErrorMsgs: all textual exception messages thrown outward by this node
// Throws: total number of exception-throwing edges (the same location can throw the same exception type multiple times)
// FilePath / Line: the code's file path and line number, taken from the first exception edge or the thrower node itself;
// the upper layer need not query node information again.
type ThrowerErrorRow struct {
	ThrowerID    string
	FilePath     string
	Line         int
	Throws       int
	ErrorTargets []string
	ErrorMsgs    []string
}

// ThrowerErrorSurfacer is an optional interface that backends can implement as needed.
// Used to fully execute "exception surface analysis" aggregate statistics in the storage layer.
// Original fallback logic: first aggregate over all exception-throwing edges, then query outgoing edges of each thrower node to obtain exception text;
// disk-backed storage requires two full-edge scans + multiple looped queries, with high overhead.
// Optimization: the backend performs two grouping aggregations internally, directly returning the assembled complete result.
//
// pathPrefix: filters exception-throwing edges by file-path prefix; an empty prefix means no scope limitation, performing full statistics.
// Results are automatically deduplicated by "thrower node + exception type" and "thrower node + exception text";
// the upper layer can proceed directly with sorting, truncation, and other post-processing without re-grouping.
//
// Optional capability: when unimplemented, automatically falls back to the original full-edge-traversal + multi-layer query logic.
type ThrowerErrorSurfacer interface {
	ThrowerErrorSurface(pathPrefix string) []ThrowerErrorRow
}

// MemberMethodInfo is a per-type aggregated member-method result row.
// MethodID: unique ID of the method node
// Name: method name, used for interface-implementation and method-override matching validation
// FilePath / StartLine: the method's file path and start line number, used for generating method-override relationship edges
// RepoPrefix: repository prefix, used by the gRPC stub call resolver for same-repository priority determination; no extra node lookup needed
type MemberMethodInfo struct {
	MethodID   string
	Name       string
	FilePath   string
	StartLine  int
	RepoPrefix string
}

// MemberMethodsByType is an optional interface that backends can implement as needed.
// Returns aggregated results in one shot: keyed by type node ID, with lists of all method information belonging to that type as values.
// Data source: all EdgeMemberOf (member-of) relationship edges whose source nodes are of method type.
//
// Original fallback logic: first query all member-of edges, then query source nodes per edge, filtering method nodes and reading fields.
// Disk-backed storage produces multiple round-trips, each node query pulling large amounts of redundant fields and metadata just to extract 4 basic fields.
// Optimization: the backend performs the join query internally, returning only the target fields the resolver needs; a single request retrieves the complete aggregated data.
//
// Constraint rules:
// 1. Returns nil directly when there is no data;
// 2. Types with no member methods do not appear in the result;
// 3. Methods belonging to the same type multiple times are automatically merged, ensuring MethodID uniqueness with no duplicates returned.
//
// Optional capability: when unimplemented, falls back to the original edge-traversal + per-node-query logic.
type MemberMethodsByType interface {
	MemberMethodsByType() map[string][]MemberMethodInfo
}

// StructuralParentEdgeRow is a structural-hierarchy parent-relationship result row.
// FromID / ToID: child node ID, parent node ID
// FromKind / ToKind: child and parent node types; the upper layer need not query nodes for type validation
// Origin: the resolution-tier identifier of the relationship edge, used in method-override inference logic to determine the override edge's origin attribute
type StructuralParentEdgeRow struct {
	FromID   string
	ToID     string
	FromKind basetypes.NodeKind
	ToKind   basetypes.NodeKind
	Origin   string
}

// StructuralParentEdges is an optional interface that backends can implement as needed.
// Queries three types of structural relationship edges in one shot: inheritance, implementation, and composition, where both endpoint nodes must be **type/interface** nodes.
// The backend directly projects and returns node IDs, node types, and edge origin identifiers, completing the query in a single request.
//
// Original fallback logic: first read all edges in full, then query source and target nodes per edge for type filtering.
// Disk-backed storage must load approximately 286k full edges, plus massive node queries, with extreme overhead.
// Optimization: the backend performs dual-node-type filtering and join queries internally, returning only valid structural-relationship data.
//
// Rule constraints:
// 1. Returns nil directly when there is no data;
// 2. Automatically filters invalid edges whose endpoints are not types/interfaces; the upper layer need not re-validate.
//
// Optional capability: when unimplemented, falls back to the original full-edge-traversal + per-node-query filtering logic.
type StructuralParentEdges interface {
	StructuralParentEdges() []StructuralParentEdgeRow
}

// CrossRepoCandidateRow is a cross-repository candidate edge result row.
// Edge: the original base-type edge instance; the upper layer rewrites its CrossRepo flag and generates the corresponding cross-repository type edge
// FromRepo: the repository prefix of the source node
// ToRepo: the repository prefix of the target node
type CrossRepoCandidateRow struct {
	Edge     *basetypes.Edge
	FromRepo string
	ToRepo   string
}

// CrossRepoCandidates is an optional interface that backends can implement as needed.
// Returns qualifying edges in a single query:
// 1. The edge type has a corresponding cross-repository mapping type;
// 2. The edge's two endpoint nodes belong to **different non-empty repositories**.
//
// Original fallback logic: read all edges in full, then query source and target nodes per edge to obtain repository identifiers and determine whether they are cross-repository.
// Disk-backed storage must transfer the full table data and produces a large number of node queries, with poor efficiency.
// Optimization: the backend filters uniformly by the two conditions of specified edge type and mismatched repository prefixes, returning only valid cross-repository candidate edges.
//
// Input baseKinds: the base edge-type set (types for which the system has defined cross-repository mappings); the backend must strictly use this set for matching.
// In single-repository environments or when nodes have no repository prefix, returns empty results directly.
//
// Optional capability: when unimplemented, falls back to the original full-edge-traversal + per-node-query determination logic.
type CrossRepoCandidates interface {
	CrossRepoCandidates(baseKinds []basetypes.EdgeKind) []CrossRepoCandidateRow
}

// ExtractCandidateRow is a code-extraction candidate-node statistics result row.
// NodeID: unique node identifier
// Name: node name
// FilePath: file path the node belongs to
// StartLine / EndLine: code start line, end line
// LineCount: total code lines (end line - start line + 1); records with start/end line of 0 are filtered by the backend
// CallerCount: number of callers (deduplicated by source node + edge type)
// FanOut: number of outgoing calls (deduplicated by target node + edge type)
type ExtractCandidateRow struct {
	NodeID      string
	Name        string
	FilePath    string
	StartLine   int
	EndLine     int
	LineCount   int
	CallerCount int
	FanOut      int
}

// ExtractCandidatesScanner is an optional interface that backends can implement as needed.
// Used for code-extraction candidate-node ranking and filtering; the storage layer performs two rounds of aggregate join queries:
// deduplicated incoming-call and outgoing-call counts per endpoint, then joined with node base information.
//
// Original fallback logic: read all nodes in full, then query incoming and outgoing edges per node for statistics.
// A gortex workspace has ~30k nodes, two edge queries per node, repeatedly loading full edge data just for deduplicated counting—extreme resource overhead.
// Optimization: the storage engine performs deduplicated counting and multi-threshold filtering internally, returning only the final qualifying data.
//
// Rule notes:
// 1. An empty edge-type list returns empty results directly; the business always passes call and cross-repository-call edge types;
// 2. pathPrefix filters by file-path prefix scope; an empty prefix means full-directory scanning;
// 3. The backend automatically computes code line count and filters by three thresholds: minimum lines, minimum callers, and minimum outgoing calls;
// 4. Output results are fully consistent with the original Go-layer traversal logic.
//
// Optional capability: when unimplemented, falls back to the original full-node-traversal + per-node-edge-query statistics logic.
type ExtractCandidatesScanner interface {
	ExtractCandidates(
		kinds []basetypes.EdgeKind,
		minLines, minCallers, minFanOut int,
		pathPrefix string,
	) []ExtractCandidateRow
}

// FileSymbolNameRow is a file-symbol-name result row.
// FilePath: file path, consistent with the input path
// Name: symbol name within the file, covering only functions, methods, types, and interfaces
// A single file may correspond to multiple result rows
type FileSymbolNameRow struct {
	FilePath string
	Name     string
}

// FileSymbolNamesByPaths is an optional interface that backends can implement as needed.
// In a single request, batch-queries symbol names of specified types within a given file list;
// results are automatically deduplicated and sorted by rule, returned in (file path, symbol name) dimensions.
//
// Original fallback logic: after matching related changes, calls GetFileNodes per file to query nodes,
// each result requiring a file query; multi-file scenarios produce many round-trips.
// Optimization: the backend filters files and node types in batch via IN clauses, outputting all results in a single query.
//
// Constraint rules:
// 1. An empty file-path list returns nil directly; full-table scans are forbidden;
// 2. If a target file contains no symbols of the qualifying type, it does not appear in the result;
// 3. The upper layer indexes by file path; missing paths are uniformly treated as "no corresponding symbol".
//
// Optional capability: when unimplemented, falls back to the original per-file node query logic.
type FileSymbolNamesByPaths interface {
	FileSymbolNamesByPaths(paths []string, kinds []basetypes.NodeKind) []FileSymbolNameRow
}

// ClassHierarchyRow is a class-hierarchy traversal result row.
// Path: the node-ID path recorded in BFS order starting from the seed node (excluding the seed node itself)
// EdgeKinds: the edge type for each hop, corresponding one-to-one with the Path array;
// a single-hop path has both arrays of length 1; a depth-N traversal has both arrays of length N
type ClassHierarchyRow struct {
	Path      []string
	EdgeKinds []basetypes.EdgeKind
}

// ClassHierarchyTraverser is an optional interface that backends can implement as needed.
// Performs class-inheritance subgraph traversal rooted at a specified node in the storage layer, supporting both upward and downward directions, completing in one or two requests.
//
// Original fallback logic: the business layer performed BFS level by level, querying nodes and incoming/outgoing edges separately for each level.
// With many interface implementors and traversal depths reaching 5 levels, hundreds of cross-layer requests were produced just to obtain dozens of relationship edges—extremely high overhead.
//
// Input parameter notes:
// kinds: edge types allowed for traversal (four structural edge types: inheritance, implementation, composition, override)
// depth: maximum traversal hops (depth limit)
// direction: traversal direction:
//
//	up: traverse upward along node outgoing edges
//	down: traverse downward along node incoming edges
//
// Constraint rules:
// 1. An empty edge-type list, depth ≤ 0, or non-existent seed node returns nil directly;
// 2. The backend automatically deduplicates by "path endpoint + last-hop edge type" to avoid duplicate data;
// 3. The upper layer can reconstruct the full traversal node set and relationship edges from the path and edge types.
//
// Optional capability: when unimplemented, falls back to the business-layer native BFS level-by-level query logic.
type ClassHierarchyTraverser interface {
	ClassHierarchyTraverse(
		seedID string,
		direction string,
		kinds []basetypes.EdgeKind,
		depth int,
	) []ClassHierarchyRow
}

// FileEditingContextResult is the file-editing context query result struct.
// FileNode: the file's own node
// Defines: all code nodes defined within the file (signature information obtained from metadata)
// Imports: all import-dependency edges of the file
// CalledBy: **external first-level callers** of symbols within the file (filtered to exclude intra-file calls)
// Calls: **external first-level callees** of symbols within the file (filtered to exclude intra-file calls)
type FileEditingContextResult struct {
	FileNode *basetypes.Node
	Defines  []*basetypes.Node
	Imports  []*basetypes.Edge
	CalledBy []*basetypes.Node
	Calls    []*basetypes.Node
}

// FileEditingContext is an optional extension interface.
// Retrieves the complete editing context for a single file in one shot: file node, internally defined symbols, import relationships,
// external first-level callers, and external first-level callees.
// Original fallback logic: iterated over all symbols in the file, querying callers and call chains one by one;
// a file with 30 functions triggered 60 independent queries, with extremely high round-trip overhead for disk-backed storage.
//
// Input kinds: constrains the node types that can be call targets (functions, methods).
// The full dataset is returned in multiple fixed request segments, all aggregated in the storage layer.
//
// Optional capability: when unimplemented, falls back to the original per-symbol looped call-relationship query logic.
type FileEditingContext interface {
	FileEditingContext(filePath string, kinds []basetypes.NodeKind) *FileEditingContextResult
}

// FileSubGraphReader is an optional file-subgraph read interface.
// Returns the **complete adjacency subgraph of a file** in a single request: file node, all subordinate nodes within the file, and all associated edges.
//
// Fallback logic notes:
// In-memory backends have inherently low per-node edge query overhead, so they use the original logic directly;
// disk-backed backends querying incoming/outgoing edges per node produce more requests as symbols increase; a file with 547 symbols generates nearly 5000 round-trips,
// plus additional deduplication—extremely poor efficiency.
// Optimization: the backend executes a single query based on node and edge indexes, returning the complete subgraph at once.
//
// Return rules:
// 1. Results are automatically deduplicated;
// 2. File does not exist: returns (nil, nil);
// 3. Empty file (only a file node, no code symbols): returns ([file node], nil);
// the upper layer can filter out file nodes and import nodes to obtain pure business symbols.
//
// Optional capability: when unimplemented, falls back to the original per-file-node-query + per-node-incoming/outgoing-edge-query logic.
type FileSubGraphReader interface {
	GetFileSubGraph(filePath string) (nodes []*basetypes.Node, edges []*basetypes.Edge)
}

// FrontierHop is a single-hop result unit for graph traversal.
// Edge: the relationship edge connected to the source node
// Neighbor: the adjacent node at the other end of the edge (base fields populated, metadata cleared; not needed by traversal logic)
// Purpose: during BFS traversal, retrieves edge + adjacent node in one shot, avoiding a separate node query per edge
type FrontierHop struct {
	Edge     *basetypes.Edge
	Neighbor *basetypes.Node
}

// FrontierExpander is an optional traversal-boundary expansion interface for backends.
// Given a batch of source node IDs, returns all adjacent edges of specified types plus their corresponding adjacent nodes in a single request,
// providing dedicated batch boundary-expansion capability for breadth-first traversal (BFS).
//
// forward: traversal direction:
// true  traverse along **outgoing edges** (adjacent node is the edge target)
// false traverse along **incoming edges** (adjacent node is the edge source)
// kinds: target edge-type set; must not be empty
// limit: maximum number of result rows per call, capping data volume from high-fan-out nodes to prevent query overload
//
// Fallback logic:
// Disk-backed storage prefers this interface for batch queries; if unimplemented, falls back to per-node incoming/outgoing edge queries + separate node queries.
// In-memory backends have inherently low read overhead and need no batch optimization.
type FrontierExpander interface {
	ExpandFrontier(ids []string, forward bool, kinds []basetypes.EdgeKind, limit int) []FrontierHop
}

// FileSubGraphCountReader is an optional file-subgraph counting interface for backends.
// It is a counting-only version of FileSubGraphReader: returns only all nodes within the file and the **total number of distinct edges** associated with those nodes,
// without returning full edge objects, dramatically reducing data transfer.
//
// Business context:
// File overviews, summary reports, and gcx-format output only need statistical values such as node count and total edge count;
// the original approach transferred thousands of full edge records, with extreme overhead.
// Scenarios such as JSON full output and confidence-based categorized summaries still use the full subgraph interface.
//
// Fallback logic:
// When unimplemented, first fetches the complete file subgraph, then computes the total from the edge set length;
// in-memory backends are inherently efficient; optimization benefits are significant only for disk-backed storage.
type FileSubGraphCountReader interface {
	GetFileSubGraphCounts(filePath string) (nodes []*basetypes.Node, edgeCount int)
}

// NodeDegreeByKinds is an optional per-node-type degree-counting interface for backends.
// The backend uniformly computes total incoming and outgoing edge counts for nodes of specified types, serving code knowledge-gap analysis scenarios.
//
// Original fallback: first queries all target nodes, then assembles ~30k node IDs into a list passed to the degree query,
// where the backend must compare the node list row by row, with high matching overhead.
// Optimization: directly uses node-type indexes for filtering, groups statistics by node, and completes the query by direction, fully leveraging indexes for efficiency.
//
// pathPrefix: constrains scope by file-path prefix; an empty prefix means global scanning.
// An empty node-type list returns nil directly; full-graph scans are forbidden.
//
// Return structure is consistent with NodeDegreeRow, but UsageInCount is always 0;
// knowledge-gap analysis needs only total degree, with no need for usage-subset breakdowns, avoiding unnecessary logic coupling.
//
// Optional capability: when unimplemented, falls back to the original "query node set + batch degree query by node ID list" logic.
type NodeDegreeByKinds interface {
	NodeDegreeByKinds(kinds []basetypes.NodeKind, pathPrefix string) []NodeDegreeRow
}
