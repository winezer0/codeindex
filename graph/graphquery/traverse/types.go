package traverse

import (
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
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
	// DirectionOutgoing follows edges from source nodes to reachable nodes.
	DirectionOutgoing TraversalDirection = "forward"
	// DirectionIncoming follows edges from To to From.
	DirectionIncoming TraversalDirection = "backward"
	// DirectionBoth follows incoming and outgoing edges.
	DirectionBoth TraversalDirection = "both"
)

const (
	// ProjectionNone traverses persisted edges only.
	ProjectionNone ProjectionMode = querypolicy.ProjectionPersistedOnly
	// ProjectionStandard includes the standard CodeIndex query projections.
	ProjectionStandard ProjectionMode = querypolicy.ProjectionEnabled
)

// Request configures bounded subgraph traversal.
type Request struct {
	StartID        string
	Direction      TraversalDirection
	EdgeKinds      []basetypes.EdgeKind
	Budget         Budget
	Confidence     ConfidenceFilter
	ProjectionMode ProjectionMode
}

// Result contains the visited nodes and traversed edges.
type Result struct {
	Nodes      []*basetypes.Node
	Edges      []*basetypes.Edge
	Truncation graphquery.Truncation
}
