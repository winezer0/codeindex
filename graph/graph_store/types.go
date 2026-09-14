package graph_store

import "github.com/winezer0/parser/basetypes"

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

// SidecarSnapshot contains the auxiliary facts that must move with a graph snapshot.
type SidecarSnapshot struct {
	ConstantValues []ConstantValueRow
}

// EdgeReindex is the edge-relationship reindex data carrier, used for ReindexEdges operations.
// Edge: points to the modified graph edge instance whose index must be rebound by the storage layer.
// OldKey: the complete original edge identity captured before the edge was modified.
type EdgeReindex struct {
	Edge     *basetypes.Edge    // The independent replacement edge
	OldKey   *basetypes.EdgeKey // Exact original identity captured before mutation; required
	Original *basetypes.Edge    // Optional caller object updated only after a successful write
}

// EdgeProvenanceUpdate is the edge-origin-tier update data carrier, used for batch-updating edge provenance information.
// Edge: the graph edge object to be upgraded to a higher resolution origin tier.
// NewOrigin: the target new origin identifier; a persisted update (and version bump) occurs only when the new value differs from the currently stored value.
type EdgeProvenanceUpdate struct {
	Edge      *basetypes.Edge // The graph edge instance to be updated
	NewOrigin string          // The new resolution origin/tier identifier
}
