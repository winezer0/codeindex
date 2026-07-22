package graph_store

import (
	"github.com/winezer0/parser/basetypes"
)

// GraphStats is the graph data statistics summary struct.
// Stores count statistics for the code graph across dimensions such as nodes, edges, types, and languages.
type GraphStats struct {
	// TotalNodes is the total number of nodes.
	TotalNodes int `json:"total_nodes"`
	// TotalEdges is the total number of associated edges.
	TotalEdges int `json:"total_edges"`
	// ByKind groups counts by associated edge type: key=edge type, value=corresponding count.
	ByKind map[string]int `json:"by_kind"`
	// ByLanguage groups counts by programming language: key=language name, value=corresponding count.
	ByLanguage map[string]int `json:"by_language"`
}

// ConstantValueRow is a single constant-value data storage entry.
// Records the constant node ID, the file path it belongs to (supporting per-file bulk data cleanup), and the constant literal content.
type ConstantValueRow struct {
	NodeID   string // Unique identifier of the constant node
	FilePath string // File path where the constant resides
	Value    string // Original literal value of the constant
}

// RefFact is a code-reference-relationship persistence data entry.
// Stores a complete code reference association: from source node FromID to target node ToID, along with the resolution origin tier.
// Data is persisted per source file, supporting traceability and diff comparison.
// Distinct from the ordinary code graph: this structure stores **fully resolved** reference targets and five-tier origin information;
// when ambiguous references exist, the candidate node list is stored in Candidates for subsequent disambiguation and data auditing.
type RefFact struct {
	RepoPrefix string   // Repository prefix the entry belongs to
	FromID     string   // Reference source node ID
	ToID       string   // Referenced target node ID
	Kind       string   // Association-relationship type (call, reference, etc.)
	RefName    string   // Original name of the referenced symbol
	Line       int      // Line number in the code
	Origin     string   // Precise resolution origin tier
	Tier       string   // Coarse origin classification label
	Candidates []string // Candidate node ID list for ambiguous scenarios
	FilePath   string   // Source file path the entry belongs to (redundant field for fast per-file lookup)
	Lang       string   // Programming language of the code
}

// EdgeReindex is the edge-relationship reindex data carrier, used for ReindexEdges operations.
// Edge: points to the modified graph edge instance whose index must be rebound by the storage layer.
// OldTo: the original target node ID before the edge was modified; the storage layer uses this to clean up the old index and write the new one.
type EdgeReindex struct {
	Edge  *basetypes.Edge // The changed graph edge object
	OldTo string          // The original target node ID before the edge was modified
}

// EdgeProvenanceUpdate is the edge-origin-tier update data carrier, used for batch-updating edge provenance information.
// Edge: the graph edge object to be upgraded to a higher resolution origin tier.
// NewOrigin: the target new origin identifier; a persisted update (and version bump) occurs only when the new value differs from the currently stored value.
type EdgeProvenanceUpdate struct {
	Edge      *basetypes.Edge // The graph edge instance to be updated
	NewOrigin string          // The new resolution origin/tier identifier
}

// ChurnEnrichment is the node code-churn enrichment information.
// Splits the code-commit-churn data that was previously stored in node metadata (meta) into this dedicated auxiliary struct.
// Maps one-to-one with the churn and churn_meta data structures output by the internal/churn module.
// Note: HeadSHA, Branch, and ComputedAt are valid only for file nodes; these fields are empty for code-symbol nodes.
type ChurnEnrichment struct {
	NodeID       string  // Unique node ID
	RepoPrefix   string  // Repository prefix the node belongs to
	CommitCount  int     // Cumulative commit count
	AgeDays      int     // Code age in days
	ChurnRate    float64 // Code churn rate
	LastAuthor   string  // Last author to commit
	LastCommitAt string  // Last commit time, in RFC3339 format
	HeadSHA      string  // Current head commit SHA of the repository
	Branch       string  // Branch the node belongs to
	ComputedAt   string  // Data computation time, in RFC3339 format
}

// CoverageEnrichment is the node code-coverage enrichment information.
// Splits the coverage data that was previously stored in node metadata (meta) into this dedicated strongly-typed auxiliary struct.
type CoverageEnrichment struct {
	NodeID      string  // Unique node identifier
	RepoPrefix  string  // Repository prefix the node belongs to
	CoveragePct float64 // Code coverage percentage
	NumStmt     int     // Total number of code statement lines
	Hit         int     // Number of statement lines covered by tests
}

// ReleaseEnrichment is the file-node release-version enrichment information.
// Records the version label at which a file first appeared, split from the original node metadata.
type ReleaseEnrichment struct {
	NodeID     string // Unique node ID
	RepoPrefix string // Repository prefix the node belongs to
	AddedIn    string // Version/tag in which the file was first introduced
}

// BlameEnrichment is the node code-line attribution enrichment information.
// Stores data about the most recent committer of the code, split from the original node metadata.
// Timestamp is a Unix timestamp, in seconds.
type BlameEnrichment struct {
	NodeID     string // Unique node ID
	RepoPrefix string // Repository prefix the node belongs to
	Commit     string // Corresponding commit hash
	Email      string // Committer email address
	Timestamp  int64  // Last commit time (Unix timestamp in seconds)
}
