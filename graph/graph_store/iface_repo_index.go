package graph_store

import "context"

// RepoIndexState is the repository-level index freshness provenance record, persisted after full/incremental indexing completes.
// Contains: the Git commit version corresponding to the current graph data, whether the workspace had uncommitted changes at indexing time,
// the Merkle workspace fingerprint used to determine whether a full scan can be skipped, the total node/edge counts used to verify index integrity,
// and a JSON map of the extractor versions for each language used to generate the current graph data.
//
// This struct is the repository-side storage carrier for the freshness validation layer; per-file freshness information is stored in Merkle leaf hashes (salted file-content hashes) and the file-modification-time ledger.
type RepoIndexState struct {
	ScopeID           string // Complete project scope owning the freshness snapshot
	WorkspaceID       string // Workspace owning the freshness snapshot
	RepositoryID      string // Repository owning the freshness snapshot
	RepoPrefix        string // Repository isolation prefix, distinguishing multiple repositories
	ProjectID         string // Project within the repository, normally the root project for freshness
	IndexedSHA        string // Git Commit SHA corresponding to the index time
	Dirty             bool   // Whether the workspace had uncommitted modifications at indexing time
	IndexedAt         int64  // Index completion timestamp, Unix seconds
	WorkspaceFP       string // Merkle root fingerprint of the workspace at index time
	NodeCount         int    // Total number of nodes in the current repository graph
	EdgeCount         int    // Total number of associated edges in the current repository graph
	ExtractorVersions string // JSON-serialized per-language versions plus the reserved context-contract marker
}

// RepoIndexStateWriter is the repository-index-state write interface, responsible for persisting single-repository index freshness information.
// Storage backends that do not support persisted state need not implement this interface; the indexer uses a type assertion to check, skipping writes directly when unimplemented, consistent with the file-modification-time ledger logic.
type RepoIndexStateWriter interface {
	SetRepoIndexStateContext(context.Context, RepoIndexState) error
}

// RepoIndexStateReader is the repository-index-state read interface, reading the index freshness record for a specified repository.
// Returns a boolean indicating whether a historical record exists: false means the repository has never been indexed or was indexed before this feature was launched; the caller treats this as "freshness unknown" and does not block the indexing flow.
type RepoIndexStateReader interface {
	GetRepoIndexStateContext(context.Context, string) (RepoIndexState, bool, error)
}

// DBStatReporter is an optional extension interface for querying the disk usage in bytes of the underlying database file and write-ahead log (WAL).
// Metrics are exposed through the service health-check interface to facilitate observation of unbounded WAL growth; in-memory storage backends need not implement this interface.
type DBStatReporter interface {
	DBStats() (dbBytes, walBytes int64)
}
