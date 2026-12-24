package graphquery

import (
	"context"

	"github.com/winezer0/codeindex/analysiscontract"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

// CallPath is an ordered source-to-target path with edge evidence.
type CallPath struct {
	Nodes            []string
	Edges            []*basetypes.Edge
	RelationContexts []RelationContext
	Confidence       float64
	State            querypolicy.ResolutionState
}

// CallPathGap records incomplete reachability evidence.
type CallPathGap struct {
	Code              string
	From              string
	To                string
	BreakpointNodeID  string
	TargetNodeID      string
	Kind              basetypes.EdgeKind
	Origin            string
	Vias              []string
	DispatchReason    string
	EvidenceEdges     []*basetypes.Edge
	CandidateNodeIDs  []string
	CandidateEvidence []basetypes.CandidateEvidence
	BoundaryEdge      *basetypes.Edge
	Confidence        float64
	Truncated         bool
	LowerBound        *int
}

// EdgeRef identifies persisted edge evidence without resolving its target.
type EdgeRef struct {
	From      string
	To        string
	Kind      basetypes.EdgeKind
	FilePath  string
	Line      int
	SourceCol int // One-based UTF-8 byte column; zero is unknown.
	ArgCount  string
	Alias     string
}

// PotentialPath preserves a confirmed prefix and unresolved boundary.
type PotentialPath struct {
	PrefixNodes       []string
	PrefixEdges       []*basetypes.Edge
	BoundaryEdge      *basetypes.Edge
	BoundaryRef       EdgeRef
	Status            string
	Confidence        float64
	ResolverReason    string
	CandidateEvidence []basetypes.CandidateEvidence
}

// CallPathResult is the result of a bounded call-path query.
type CallPathResult struct {
	Paths          []CallPath
	PotentialPaths []PotentialPath
	Gaps           []CallPathGap
	Stats          QueryStats
	Truncation
	LowerBound *int
}

// MultiTargetCallPathResult contains paths to reachable targets under one budget.
type MultiTargetCallPathResult struct {
	Paths          map[string][]CallPath
	PotentialPaths []PotentialPath
	Gaps           []CallPathGap
	Stats          QueryStats
	Truncated      bool
}

// TraversalQuery exposes generic graph traversal to the composition root.
type TraversalQuery interface {
	QueryContext(context.Context, QueryRequest) (QueryResult, error)
	OutgoingEdgesContext(context.Context, string, querypolicy.Policy) ([]*basetypes.Edge, error)
	IncomingEdgesContext(context.Context, string, querypolicy.Policy) ([]*basetypes.Edge, error)
	QueryRelations(context.Context, RelationQueryRequest) (RelationQueryResult, error)
	AnalysisRevision() analysiscontract.Revision
}

// SeedQueryService exposes seed resolution and seed-backed traversal.
type SeedQueryService interface {
	QueryForward(context.Context, []SeedQuery, querypolicy.Policy) (SeedQueryResult, error)
	QueryReverse(context.Context, []SeedQuery, querypolicy.Policy) (SeedQueryResult, error)
	QueryBetween(context.Context, []SeedQuery, []SeedQuery, querypolicy.Policy) (SeedQueryResult, error)
}
