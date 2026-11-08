package toolscontract

import (
	"context"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/parser/basetypes"
)

// MaxValueFlowDiscoveryWork bounds sentinel reads in the public discovery operation.
const MaxValueFlowDiscoveryWork = 1000000

// ValueFlowDiscoveryBudget bounds callable discovery rather than parser extraction.
type ValueFlowDiscoveryBudget struct {
	MaxCandidates int `json:"max_candidates,omitempty"`
	MaxDepth      int `json:"max_depth,omitempty"`
	MaxNodes      int `json:"max_nodes,omitempty"`
	MaxEdges      int `json:"max_edges,omitempty"`
	MaxFanout     int `json:"max_fanout,omitempty"`
}

// ValueFlowDiscoveryRequest selects exact graph endpoints for readonly upgrade-owner discovery.
type ValueFlowDiscoveryRequest struct {
	EndpointIDs              []string                 `json:"endpoint_ids"`
	Budget                   ValueFlowDiscoveryBudget `json:"budget,omitempty"`
	ExpectedSnapshotIdentity string                   `json:"expected_snapshot_identity,omitempty"`
}

// ValueFlowDiscoveryCandidate preserves the native owner, ranking, and ambiguity evidence.
// It is a preparation suggestion, not a proven source, sink, or vulnerability.
type ValueFlowDiscoveryCandidate struct {
	Node      NodeInfo           `json:"node"`
	Score     float64            `json:"score"`
	Reason    basetypes.EdgeKind `json:"reason"`
	Evidence  []string           `json:"evidence,omitempty"`
	Ambiguous bool               `json:"ambiguous,omitempty"`
}

// ValueFlowDiscoveryResult retains partial results and distinguishes missing IDs from no owners.
type ValueFlowDiscoveryResult struct {
	SnapshotIdentity   string                        `json:"snapshot_identity"`
	AnalysisRevision   analysiscontract.Revision     `json:"analysis_revision"`
	Budget             ValueFlowDiscoveryBudget      `json:"budget"`
	Candidates         []ValueFlowDiscoveryCandidate `json:"candidates"`
	MissingEndpointIDs []string                      `json:"missing_endpoint_ids"`
	Truncation         QueryTruncation               `json:"truncation"`
}

// PreparationQueryService exposes readonly evidence for explicit bounded preparation.
type PreparationQueryService interface {
	DiscoverValueFlowCandidates(context.Context, ValueFlowDiscoveryRequest) (ValueFlowDiscoveryResult, error)
}
