package graph_store

import (
	"github.com/winezer0/codeindex/graphsidecar"
	"github.com/winezer0/parser/basetypes"
)

// GraphStats is the graph data statistics summary struct.
// Stores count statistics for the code graph across dimensions such as nodes, edges, types, and languages.
type GraphStats struct {
	// TotalNodes is the total number of nodes.
	TotalNodes int `json:"total_nodes"`
	// TotalEdges is the total number of associated edges.
	TotalEdges int `json:"total_edges"`
	// ByKind groups node counts by node kind: key=node kind, value=corresponding count.
	ByKind map[string]int `json:"by_kind"`
	// ByLanguage groups nodes by source language; an empty key is retained to expose invalid metadata.
	ByLanguage map[string]int `json:"by_language"`
}

// ConstantValueRow is a single constant-value data storage entry.
// Records the constant node ID, the file path it belongs to (supporting per-file bulk data cleanup), and the constant literal content.
type ConstantValueRow struct {
	WorkspaceID string
	ScopeID     string
	RepoPrefix  string
	NodeID      string // Unique identifier of the constant node
	FilePath    string // File path where the constant resides
	Value       string // Original literal value of the constant
}

// RefFact is a code-reference-relationship persistence data entry.
// Stores a complete code reference association: from source node FromID to target node ToID, along with the resolution origin tier.
// Data is persisted per source file, supporting traceability and diff comparison.
// Distinct from the ordinary code graph: this structure stores **fully resolved** reference targets and five-tier origin information;
// when ambiguous references exist, the candidate node list is stored in Candidates for subsequent disambiguation and data auditing.
type RefFact struct {
	WorkspaceID string   // Workspace the entry belongs to
	ScopeID     string   // Complete code scope the entry belongs to
	RepoPrefix  string   // Canonical repository identity
	FromID      string   // Reference source node ID
	ToID        string   // Referenced target node ID
	Kind        string   // Association-relationship type (call, reference, etc.)
	RefName     string   // Original name of the referenced symbol
	Line        int      // Line number in the code
	Origin      string   // Precise resolution origin tier
	Candidates  []string // Candidate node ID list for ambiguous scenarios
	FilePath    string   // Source file path the entry belongs to (redundant field for fast per-file lookup)
	Lang        string   // Programming language of the code
}

// SidecarSnapshot contains the auxiliary facts that must move with a graph snapshot.
type SidecarSnapshot struct {
	ConstantValues []ConstantValueRow
	RefFacts       []RefFact
	Churn          []graphsidecar.Churn
	Coverage       []graphsidecar.Coverage
	Releases       []graphsidecar.Release
	Blame          []graphsidecar.Blame
}

// EdgeReindex is the edge-relationship reindex data carrier, used for ReindexEdges operations.
// Edge: points to the modified graph edge instance whose index must be rebound by the storage layer.
// OldKey: the complete original edge identity captured before the edge was modified.
type EdgeReindex struct {
	Edge   *basetypes.Edge    // The changed graph edge object
	OldKey *basetypes.EdgeKey // Exact original identity captured before mutation; required
}

// EdgeProvenanceUpdate is the edge-origin-tier update data carrier, used for batch-updating edge provenance information.
// Edge: the graph edge object to be upgraded to a higher resolution origin tier.
// NewOrigin: the target new origin identifier; a persisted update (and version bump) occurs only when the new value differs from the currently stored value.
type EdgeProvenanceUpdate struct {
	Edge      *basetypes.Edge // The graph edge instance to be updated
	NewOrigin string          // The new resolution origin/tier identifier
}
