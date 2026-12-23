// Package graphquery provides reusable graph traversal and query-time relation projection.
package graphquery

import (
	"context"

	"github.com/winezer0/codeindex/analysiscontract"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

// QueryRequest describes a directional graph query.
type QueryRequest struct {
	Starts    []string
	Targets   []string
	Direction querypolicy.Direction
	Policy    querypolicy.Policy
}

// Path is an ordered source-to-target graph path.
type Path struct {
	Nodes []string
	Edges []*basetypes.Edge
	// State is derived from target shape without changing persisted edge identity.
	State querypolicy.ResolutionState
	// RelationContexts preserves query-time provenance for every path edge.
	RelationContexts []RelationContext
	// Confidence is the effective path confidence when seed candidates are involved.
	Confidence float64
	// ValueProof is independent of relation resolution and whole-query completeness.
	// It is empty when the path contains no value propagation evidence.
	ValueProof string
}

// QueryResult contains paths and traversal diagnostics.
type QueryResult struct {
	// RootEdges retains accepted neighborhood adjacency even when a cycle has no leaf path.
	// A present root with no edges was evaluated; an absent root may be unprocessed.
	RootEdges     map[string][]*basetypes.Edge
	Paths         []Path
	BoundaryPaths []Path
	Reachable     []string
	Visited       int
	Truncation
	Diagnostics []QueryDiagnostic
	Gaps        []QueryGap
	Stats       QueryStats
	// Error is populated when a context-aware reader reports a backend failure.
	// Callers requiring explicit propagation should use QueryContext.
	Error error
}

// QueryGap records normal exclusions or incomplete evidence without claiming
// that a target is unreachable. Nature keeps their completeness effects explicit.
type QueryGap struct {
	Nature           analysiscontract.DiagnosticNature
	Diagnostic       *basetypes.StageDiagnostic
	Code             string
	Scope            analysiscontract.GapScope
	From             string
	To               string
	BreakpointNodeID string
	PrefixNodeIDs    []string
	BoundaryEdge     *basetypes.Edge
	Kind             basetypes.EdgeKind
	Truncated        bool
	LowerBound       int
}

// RelationContext carries the relation descriptor and query-time evidence.
type RelationContext struct {
	Relation   basetypes.RelationDescriptor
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
	ResolutionState  querypolicy.ResolutionState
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
	ReadEdges         int
	EvaluatedEdges    int
	MaterializedEdges int
	TruncationReasons []string
}

// RelationQueryRequest describes bounded direct or transitive relation traversal.
type RelationQueryRequest struct {
	NodeID                     string
	Profile                    basetypes.FlowProfile
	Budget                     querypolicy.Budget
	AllowedKinds               []basetypes.EdgeKind
	Confidence                 querypolicy.ConfidenceFilter
	IncludePotentialCandidates bool
	IncludeDynamicCandidates   bool
	Reverse                    bool
	Scope                      NodeScope
}

// NodeScope restricts traversal to one graph identity scope.
type NodeScope struct {
	WorkspaceID string
	RepoPrefix  string
	ProjectID   string
	ScopeID     string
	Package     string
	Language    string
}

// RelationQueryResult contains reached relation edges and truncation diagnostics.
type RelationQueryResult struct {
	Edges      []*basetypes.Edge
	Truncation Truncation
	Stats      QueryStats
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
	ExactSymbol     string
	FilePath        string
	Line            int
	Language        string
	RequireLanguage bool
	RepoPrefix      string
	WorkspaceID     string
	ProjectID       string
	ScopeID         string
	Package         string
	TypeName        string
	Receiver        string
}

// SeedResolvePolicy controls fuzzy seed matching and candidate limits.
type SeedResolvePolicy struct {
	AllowFuzzy               bool
	RequireQualifiedIdentity bool
	AllowTextIdentityLookup  bool
	MinScore                 float64
	MaxCandidates            int
	Relations                []basetypes.EdgeKind
}

// SeedCandidate is a ranked symbol candidate produced by SeedResolver.
type SeedCandidate struct {
	Node                *basetypes.Node
	Score               float64
	Reason              string
	Exact               bool
	ExactIdentity       bool
	IdentityConstrained bool
	Ambiguous           bool
	Evidence            []string
}

// SeedResolution retains bounded candidate results and whether candidates were omitted.
type SeedResolution struct {
	Candidates     []SeedCandidate
	CandidateCount int
	Truncated      bool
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
	OutgoingContext(context.Context, string, querypolicy.Policy) ([]*basetypes.Edge, error)
	IncomingContext(context.Context, string, querypolicy.Policy) ([]*basetypes.Edge, error)
	OutgoingContextBatch(context.Context, []string, querypolicy.Policy) (map[string][]*basetypes.Edge, error)
	IncomingContextBatch(context.Context, []string, querypolicy.Policy) (map[string][]*basetypes.Edge, error)
}

// Truncation describes bounded work without implying non-reachability.
type Truncation struct {
	Truncated    bool
	Reasons      []string
	ScannedNodes int
	ScannedEdges int
	Depth        int
}

// Reason constants provide stable truncation diagnostics across query types.
const (
	TruncationMaxNodes           = "max_nodes"
	TruncationMaxEdges           = "max_edges"
	TruncationMaxDepth           = "max_depth"
	TruncationMaxNodeOccurrences = "max_node_occurrences"
	TruncationPathBudget         = "path_budget"
	TruncationStateBudget        = "state_budget"
	TruncationFanoutBudget       = "fanout_budget"
	TruncationCancelled          = "cancelled"
	TruncationGeneric            = "truncated"
	GapNoPath                    = analysiscontract.GapNoPath
	TruncationMaxFanout          = "max_fanout"
	TruncationMaxPaths           = "max_paths"
	TruncationMaxStates          = "max_states"
	TruncationMaxCandidates      = "max_candidates"
)
