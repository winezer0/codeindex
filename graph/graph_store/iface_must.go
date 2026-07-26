package graph_store

// ChurnEnrichmentWriter is the code churn enrichment data interface (optional
// extension capability). Persists code commit churn data independently in a
// dedicated auxiliary store, rather than in the node's generic metadata. If the
// storage backend does not implement this interface, the system falls back to the
// old approach, writing data to Node.Meta.
type ChurnEnrichmentWriter interface {
	// BulkSetChurn writes code churn enrichment data for the specified repo in
	// bulk.
	BulkSetChurn(repoPrefix string, rows []ChurnEnrichment) error
	// DeleteChurn batch-deletes the corresponding code churn data by node ID.
	DeleteChurn(nodeIDs []string) error
}

// ChurnEnrichmentReader is the code churn enrichment data read interface
// (counterpart to ChurnEnrichmentWriter).
// ChurnRows: queries all code churn data under the specified repo prefix.
// When the repo prefix is an empty string, returns data for all repos, used for
// cross-repo global statistics; the upper-layer business logic performs node
// filtering.
type ChurnEnrichmentReader interface {
	ChurnRows(repoPrefix string) []ChurnEnrichment
}

// CoverageEnrichmentWriter is the code coverage enrichment data write interface.
// Uses an independent strongly-typed auxiliary store to manage coverage data; this
// is an optional capability. When the storage backend does not implement this
// interface, it automatically falls back to writing data to the node's native
// metadata Meta.
type CoverageEnrichmentWriter interface {
	// BulkSetCoverage writes coverage data for the specified repo in bulk.
	BulkSetCoverage(repoPrefix string, rows []CoverageEnrichment) error
	// DeleteCoverage batch-deletes the corresponding coverage data by node ID.
	DeleteCoverage(nodeIDs []string) error
}

// CoverageEnrichmentReader is the code coverage enrichment data read interface.
// Queries coverage data for the specified repo; when the repo prefix is empty,
// returns data for all repos.
type CoverageEnrichmentReader interface {
	CoverageRows(repoPrefix string) []CoverageEnrichment
}

// ReleaseEnrichmentWriter is the version release enrichment data write interface.
// Uses an independent strongly-typed auxiliary store to manage version release
// data.
type ReleaseEnrichmentWriter interface {
	// BulkSetReleases writes version release data for the specified repo in bulk.
	BulkSetReleases(repoPrefix string, rows []ReleaseEnrichment) error
	// DeleteReleases batch-deletes version release data by node ID.
	DeleteReleases(nodeIDs []string) error
}

// ReleaseEnrichmentReader is the version release enrichment data read interface.
// Queries version release data for the corresponding repo; when the repo prefix
// is empty, returns data for all repos.
type ReleaseEnrichmentReader interface {
	ReleaseRows(repoPrefix string) []ReleaseEnrichment
}

// BlameEnrichmentWriter is the code line ownership / responsible-person enrichment
// data write interface. Stores code line commit ownership information in an
// independent strongly-typed auxiliary struct, separate from native node metadata.
type BlameEnrichmentWriter interface {
	// BulkSetBlame writes code line ownership data for the specified repo in bulk.
	BulkSetBlame(repoPrefix string, rows []BlameEnrichment) error
	// DeleteBlame batch-deletes the corresponding ownership data by node ID.
	DeleteBlame(nodeIDs []string) error
}

// BlameEnrichmentReader is the code line ownership information read interface.
// Reads line ownership data for the specified repo; when the repo prefix is an
// empty string, returns data for all repos.
type BlameEnrichmentReader interface {
	BlameRows(repoPrefix string) []BlameEnrichment
}

// ConstantValueWriter is the constant value data write interface (optional
// extension capability). Specifically persists literal values (string/number) of
// constant-type nodes, stored independently indexed by node ID. Distinguished from
// traditional gob-encoded generic metadata: metadata cannot be indexed and requires
// decoding on each load, resulting in poor performance. The parser can quickly read
// the true constant value through this interface, enabling cross-file constant
// reference resolution. This interface's design philosophy is consistent with the
// ConstantValueWriter interface.
//
// rows: stores the corresponding literal text content keyed by constant node ID;
// empty input performs no operation.
// DeleteConstantValuesByFiles: batch-deletes constant data by file, used for file
// re-indexing and data eviction scenarios, ensuring persistent data stays
// synchronized with the in-memory graph's live state.
type ConstantValueWriter interface {
	// BulkSetConstantValues writes constant data for the specified repo in bulk.
	BulkSetConstantValues(repoPrefix string, rows []ConstantValueRow) error
	// DeleteConstantValuesByFiles batch-deletes the corresponding constant data by
	// file path.
	DeleteConstantValuesByFiles(repoPrefix string, files []string) error
}

// ConstantValueReader is the constant value data read interface, corresponding to
// ConstantValueWriter's write capability. Queries the corresponding constant values
// for the given node ID list, returning a fresh map (node ID → constant text value).
// Node IDs with no matching data are automatically filtered; passing an empty list
// returns an empty map directly.
type ConstantValueReader interface {
	ConstantValuesByNodeIDs(nodeIDs []string) (map[string]string, error)
}
