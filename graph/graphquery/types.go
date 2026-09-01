// Package graphquery provides reusable graph traversal and query-time relation projection.
package graphquery

import (
	"context"
	"github.com/winezer0/parser/basetypes"
)

// Direction controls the traversal orientation of a graph query.
type Direction string

const (
	// DirectionForward follows edges from source nodes to reachable nodes.
	DirectionForward Direction = "forward"
	// DirectionReverse follows edges backwards from sink nodes to predecessor nodes.
	DirectionReverse Direction = "reverse"
	// DirectionBidirectional searches from sources and sinks until the frontiers meet.
	DirectionBidirectional Direction = "bidirectional"
)

// ReturnMode controls how paths sharing the same endpoints are returned.
type ReturnMode string

const (
	// ReturnBestPairs keeps one deterministic best path for every source/target pair.
	ReturnBestPairs ReturnMode = "best_pairs"
	// ReturnShortestPair keeps one shortest path for every source/target pair.
	ReturnShortestPair ReturnMode = "shortest_pair"
	// ReturnTopPaths returns multiple paths for each endpoint pair up to MaxPaths.
	ReturnTopPaths ReturnMode = "top_paths"
)

// ResolutionState describes the query-time target shape of a relation.
type ResolutionState string

const (
	// StateResolved identifies an edge with one resolved target.
	StateResolved ResolutionState = "resolved"
	// StateCandidate identifies a query-time candidate branch.
	StateCandidate ResolutionState = "candidate"
	// StateUnresolved identifies an edge whose target remains unresolved.
	StateUnresolved ResolutionState = "unresolved"
)

// ResolutionStates returns every supported query target state.
func ResolutionStates() []ResolutionState {
	return []ResolutionState{StateResolved, StateCandidate, StateUnresolved}
}

// IsResolutionState reports whether state belongs to the public query contract.
func IsResolutionState(state ResolutionState) bool {
	for _, known := range ResolutionStates() {
		if state == known {
			return true
		}
	}
	return false
}

// ConfidenceFilter selects target shapes and evidence origins.
type ConfidenceFilter struct {
	Origins []string
	States  []ResolutionState
}

// Policy controls edge filtering, projections, and traversal budgets.
type Policy struct {
	Profile                  basetypes.FlowProfile
	AllowedKinds             []basetypes.EdgeKind
	AllowedFamilies          []basetypes.RelationFamily
	AllowedLayers            []basetypes.RelationLayer
	IncludeRoutes            bool
	IncludeDispatch          bool
	IncludeDynamicCandidates bool
	Confidence               ConfidenceFilter
	MaxDepth                 int
	MaxPaths                 int
	MaxFanout                int
	MaxStates                int
	MaxCandidateBranches     int
	ReturnMode               ReturnMode
	AllowFuzzySeeds          bool
	MinSeedConfidence        float64
	MaxSeedCandidates        int
	// SeedRelations controls strict relation-site matching. Empty means calls.
	SeedRelations []basetypes.EdgeKind
}

// QueryRequest describes a directional graph query.
type QueryRequest struct {
	Starts    []string
	Targets   []string
	Direction Direction
	Policy    Policy
}

// Path is an ordered source-to-target graph path.
type Path struct {
	Nodes []string
	Edges []*basetypes.Edge
	// State is derived from target shape without changing persisted edge identity.
	State ResolutionState
	// RelationContexts preserves query-time provenance for every path edge.
	RelationContexts []RelationContext
	// Confidence is the effective path confidence when seed candidates are involved.
	Confidence float64
}

// QueryResult contains paths and traversal diagnostics.
type QueryResult struct {
	Paths       []Path
	Reachable   []string
	Visited     int
	Truncated   bool
	Diagnostics []QueryDiagnostic
	Gaps        []QueryGap
	Stats       QueryStats
	// Error is populated when a context-aware reader reports a backend failure.
	// Callers requiring explicit propagation should use QueryContext.
	Error error
}

// QueryGap records incomplete reachability evidence without claiming that a
// target is unreachable. Adapters can preserve this information across
// process or package boundaries.
type QueryGap struct {
	Code       string
	From       string
	To         string
	Kind       basetypes.EdgeKind
	Truncated  bool
	LowerBound int
}

// RelationContext describes the atomic relation selected during traversal.
type RelationContext struct {
	AtomicKind basetypes.EdgeKind
	Family     basetypes.RelationFamily
	Layer      basetypes.RelationLayer
	Origin     string
	Confidence float64
	// SemanticSource identifies the provider that supplied semantic evidence.
	SemanticSource string
	// ResolverReason explains why a resolver classified or retained this edge.
	ResolverReason string
	// CandidateNodeIDs contains only explicit resolver candidates. An unresolved
	// endpoint is never inferred as a candidate.
	CandidateNodeIDs []string
	// CandidateEvidence preserves the resolver's auditable match evidence.
	CandidateEvidence []basetypes.CandidateEvidence
	// ResolutionState is derived from the persisted endpoint and candidate metadata.
	ResolutionState  ResolutionState
	Vias             []string
	SourceFile       string
	Line             int
	IsUnresolved     bool
	IsSpeculative    bool
	ProjectionSource basetypes.EdgeKind
}

// QueryDiagnostic explains a rejected selector or a bounded traversal.
type QueryDiagnostic struct {
	Code    string
	Message string
	Family  basetypes.RelationFamily
	Layer   basetypes.RelationLayer
	Count   int
}

// QueryStats reports bounded traversal work and query-time projections.
type QueryStats struct {
	VisitedStates     int
	TraversedEdges    int
	ExpandedEdgeKinds int
	MaxFanout         int
	UnresolvedEdges   int
	ProjectionEdges   int
	ProjectionInputs  int
	CandidateBranches int
	TruncationReasons []string
}

// SeedQuery describes a source or sink symbol with optional caller context.
type SeedQuery struct {
	Text          string
	NodeID        string
	QualName      string
	ContextNodeID string
	// ExactFilePath restricts the resolved call site or definition to one file.
	ExactFilePath string
	// ExactLine restricts the resolved call site or definition to one line.
	ExactLine int
	// ExactEndLine restricts a definition's end line when provided.
	ExactEndLine int
	// ExactSymbol restricts the resolved target symbol name or qualified name.
	ExactSymbol string
	FilePath    string
	Line        int
	Language    string
	RepoPrefix  string
	WorkspaceID string
	ProjectID   string
	ScopeID     string
	Package     string
	TypeName    string
	Receiver    string
}

// SeedResolvePolicy controls fuzzy seed matching and candidate limits.
type SeedResolvePolicy struct {
	AllowFuzzy    bool
	MinScore      float64
	MaxCandidates int
	Relations     []basetypes.EdgeKind
}

// SeedCandidate is a ranked symbol candidate produced by SeedResolver.
type SeedCandidate struct {
	Node      *basetypes.Node
	Score     float64
	Reason    string
	Ambiguous bool
	Evidence  []string
}

// SeedQueryResult combines resolved source/sink candidates with graph paths.
type SeedQueryResult struct {
	QueryResult
	Sources []SeedCandidate
	Targets []SeedCandidate
	Nodes   map[string]*basetypes.Node
}

// ContextProjector adds non-persisted relations to a GraphView and preserves
// backend and cancellation errors.
type ContextProjector interface {
	OutgoingContext(context.Context, string, Policy) ([]*basetypes.Edge, error)
	IncomingContext(context.Context, string, Policy) ([]*basetypes.Edge, error)
}
