package toolscontract

import "github.com/winezer0/codeindex/analysiscontract"

// FlowDirection selects the frontier of a one-sided flow query.
type FlowDirection string

const (
	FlowDirectionForward FlowDirection = "forward"
	FlowDirectionReverse FlowDirection = "reverse"
)

// FlowNeighborhoodRequest queries multiple roots under one shared traversal budget.
// Paths remain ordered from source to target, including reverse queries.
type FlowNeighborhoodRequest struct {
	FlowQueryOptions
	// StopAtEntrypoints requests entry-aware reverse call exploration with unknown-source retention.
	StopAtEntrypoints bool          `json:"stop_at_entrypoints,omitempty"`
	RootIDs           []string      `json:"root_ids"`
	Direction         FlowDirection `json:"direction"`
}

// FlowRootState describes a bounded root outcome, independently of other roots.
type FlowRootState string

const (
	FlowRootFound        FlowRootState = "found"
	FlowRootNoPath       FlowRootState = "no_path"
	FlowRootNotEvaluated FlowRootState = "not_evaluated"
	FlowRootIncomplete   FlowRootState = "incomplete"
	FlowRootMissing      FlowRootState = "missing"
)

// FlowRootResult references evidence without expanding it again for every root.
type FlowRootResult struct {
	RootID      string        `json:"root_id"`
	State       FlowRootState `json:"state"`
	PathIDs     []string      `json:"path_ids,omitempty"`
	GapIDs      []string      `json:"gap_ids,omitempty"`
	BoundaryIDs []string      `json:"boundary_ids,omitempty"`
	EdgeIDs     []string      `json:"edge_ids,omitempty"`
}

// FlowNeighborhoodResult preserves the full evidence and every requested root outcome.
type FlowNeighborhoodResult struct {
	FlowEvidence
	Direction FlowDirection    `json:"direction"`
	Roots     []FlowRootResult `json:"roots"`
}

// EntrypointDiscoveryReceipt describes bounded discovery, never global entry coverage.
type EntrypointDiscoveryReceipt struct {
	KindCounts      map[string]int `json:"kind_counts,omitempty"`
	KnownCount      int            `json:"known_count"`
	ScannedNodes    int            `json:"scanned_nodes"`
	Truncated       bool           `json:"truncated"`
	CoverageUnknown bool           `json:"coverage_unknown"`
}

const (
	// GapEntrypointUnknown retains a reverse path whose source is not a known entry.
	GapEntrypointUnknown = analysiscontract.GapEntrypointUnknown
)
