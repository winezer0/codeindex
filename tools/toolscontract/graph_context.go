package toolscontract

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

// GraphContextDirection selects adjacency traversal without implying a proved flow path.
type GraphContextDirection string

const (
	GraphContextForward  GraphContextDirection = "forward"
	GraphContextBackward GraphContextDirection = "backward"
	GraphContextBoth     GraphContextDirection = "both"
)

// GraphContextRequest selects bounded context on the same snapshot as other public queries.
// IncludeProjections admits native route/method projections; false reads only stored relations.
type GraphContextRequest struct {
	RootID                   string                `json:"root_id"`
	Direction                GraphContextDirection `json:"direction,omitempty"`
	EdgeKinds                []basetypes.EdgeKind  `json:"edge_kinds,omitempty"`
	Budget                   FlowQueryBudget       `json:"budget"`
	Confidence               ConfidenceFilter      `json:"confidence,omitempty"`
	IncludeProjections       bool                  `json:"include_projections,omitempty"`
	ExpectedSnapshotIdentity string                `json:"expected_snapshot_identity,omitempty"`
}

// GraphContextResult contains detached graph context, never a source-to-sink proof.
type GraphContextResult struct {
	SnapshotIdentity string          `json:"snapshot_identity"`
	Nodes            []NodeInfo      `json:"nodes"`
	Edges            []EdgeInfo      `json:"edges"`
	Truncation       QueryTruncation `json:"truncation"`
}

// LocalDataFlowRequest selects native outgoing data-flow context without proving a complete path.
type LocalDataFlowRequest struct {
	NodeID                   string      `json:"node_id"`
	MaxEdges                 int         `json:"max_edges,omitempty"`
	Scope                    ScopeFilter `json:"scope,omitempty"`
	ExpectedSnapshotIdentity string      `json:"expected_snapshot_identity,omitempty"`
}

// LocalDataFlowResult retains detached local evidence and native work diagnostics.
type LocalDataFlowResult struct {
	SnapshotIdentity string          `json:"snapshot_identity"`
	Edges            []EdgeInfo      `json:"edges"`
	Truncation       QueryTruncation `json:"truncation"`
}

// GraphContextService exposes native bounded adjacency without leaking a backend reader.
type GraphContextService interface {
	QueryGraphContext(context.Context, GraphContextRequest) (GraphContextResult, error)
	QueryLocalDataFlow(context.Context, LocalDataFlowRequest) (LocalDataFlowResult, error)
}
