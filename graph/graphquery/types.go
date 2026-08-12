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

// Policy controls edge filtering, projections, and traversal budgets.
type Policy struct {
	AllowedKinds       []basetypes.EdgeKind
	IncludeRoutes      bool
	IncludeDispatch    bool
	IncludeSpeculative bool
	MinConfidence      float64
	MaxDepth           int
	MaxPaths           int
	MaxFanout          int
	MaxStates          int
	ReturnMode         ReturnMode
	AllowFuzzySeeds    bool
	MinSeedConfidence  float64
	MaxSeedCandidates  int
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
	// Confidence is the effective path confidence when seed candidates are involved.
	Confidence float64
}

// QueryResult contains paths and traversal diagnostics.
type QueryResult struct {
	Paths     []Path
	Reachable []string
	Visited   int
	Truncated bool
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
	Package     string
	TypeName    string
	Receiver    string
}

// SeedResolvePolicy controls fuzzy seed matching and candidate limits.
type SeedResolvePolicy struct {
	AllowFuzzy    bool
	MinScore      float64
	MaxCandidates int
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

// Projector adds non-persisted relations to a GraphView.
type Projector interface {
	Outgoing(context.Context, string, Policy) []*basetypes.Edge
	Incoming(context.Context, string, Policy) []*basetypes.Edge
}
