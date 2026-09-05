package graphtraverse

import (
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
)

const (
	defaultMaxDepth  = 10
	defaultMaxNodes  = 1000
	defaultMaxEdges  = 10000
	defaultMaxFanout = 1000
)

// TraversalDirection controls the traversal orientation of a graph query.
type TraversalDirection string

const (
	// DirectionForward follows edges from source nodes to reachable nodes.
	DirectionForward TraversalDirection = "forward"
	// DirectionBackward follows edges from To to From.
	DirectionBackward TraversalDirection = "backward"
	// DirectionBoth follows incoming and outgoing edges.
	DirectionBoth TraversalDirection = "both"
)

// ProjectionMode controls whether query-only edges join persisted edges.
type ProjectionMode string

const (
	// ProjectionNone traverses persisted edges only.
	ProjectionNone ProjectionMode = "none"
	// ProjectionStandard includes the standard CodeIndex query projections.
	ProjectionStandard ProjectionMode = "standard"
)

// Request configures bounded subgraph traversal.
type Request struct {
	StartID        string
	Direction      TraversalDirection
	EdgeKinds      []basetypes.EdgeKind
	Budget         graphquery.Budget
	Confidence     graphquery.ConfidenceFilter
	ProjectionMode ProjectionMode
}

// Result contains the visited nodes and traversed edges.
type Result struct {
	Nodes      []*basetypes.Node
	Edges      []*basetypes.Edge
	Truncation graphquery.Truncation
}
