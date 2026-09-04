package subgraph

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
)

type edgeSource interface {
	Outgoing(context.Context, string) ([]*basetypes.Edge, error)
	Incoming(context.Context, string) ([]*basetypes.Edge, error)
}

type persistedEdgeSource struct {
	reader graph_store.ContextEdgeReader
	filter graphquery.FilterOptions
}

// Outgoing returns filtered persisted outgoing edges.
func (s persistedEdgeSource) Outgoing(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	return graphquery.OutEdgesContext(ctx, s.reader, id, s.filter)
}

// Incoming returns filtered persisted incoming edges.
func (s persistedEdgeSource) Incoming(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	return graphquery.InEdgesContext(ctx, s.reader, id, s.filter)
}

type projectedEdgeSource struct {
	engine *graphquery.QueryEngine
	policy graphquery.Policy
}

// Outgoing returns the canonical outgoing query view.
func (s projectedEdgeSource) Outgoing(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	return s.engine.OutgoingEdgesContext(ctx, id, s.policy)
}

// Incoming returns the canonical incoming query view.
func (s projectedEdgeSource) Incoming(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	return s.engine.IncomingEdgesContext(ctx, id, s.policy)
}

// TraverseContext returns a bounded subgraph without mutating the graph reader.
func TraverseContext(ctx context.Context, reader graph_store.ContextQueryReader, request Request) (Result, error) {
	if ctx == nil {
		return Result{}, graph_store.ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if reader == nil {
		return Result{}, graph_store.ErrContextReaderUnavailable
	}
	request = normalizeRequest(request)
	if err := validateRequest(request); err != nil {
		return Result{}, err
	}
	start, err := reader.GetNodeContext(ctx, request.StartID)
	if err != nil {
		return Result{}, err
	}
	if start == nil {
		return Result{}, nil
	}
	source, err := newEdgeSource(ctx, reader, request)
	if err != nil {
		return Result{}, err
	}
	return traverse(ctx, reader, source, start, request)
}

// normalizeRequest applies stable traversal defaults.
func normalizeRequest(request Request) Request {
	if request.Direction == "" {
		request.Direction = DirectionForward
	}
	if request.MaxDepth <= 0 {
		request.MaxDepth = defaultMaxDepth
	}
	if request.MaxNodes <= 0 {
		request.MaxNodes = defaultMaxNodes
	}
	if request.ProjectionMode == "" {
		request.ProjectionMode = ProjectionNone
	}
	return request
}

// validateRequest rejects unsupported traversal modes.
func validateRequest(request Request) error {
	switch request.Direction {
	case DirectionForward, DirectionBackward, DirectionBoth:
	default:
		return fmt.Errorf("subgraph: unsupported direction %q", request.Direction)
	}
	switch request.ProjectionMode {
	case ProjectionNone, ProjectionStandard:
		return nil
	default:
		return fmt.Errorf("subgraph: unsupported projection mode %q", request.ProjectionMode)
	}
}

// newEdgeSource selects persisted or projected adjacency reads.
func newEdgeSource(ctx context.Context, reader graph_store.ContextQueryReader, request Request) (edgeSource, error) {
	filter := graphquery.FilterOptions{AllowedKinds: request.EdgeKinds, Confidence: request.Confidence}
	if request.ProjectionMode == ProjectionNone {
		return persistedEdgeSource{reader: reader, filter: filter}, nil
	}
	engine, err := graphquery.NewContextQueryEngine(ctx, reader)
	if err != nil {
		return nil, err
	}
	return projectedEdgeSource{engine: engine, policy: graphquery.Policy{
		AllowedKinds:          request.EdgeKinds,
		Confidence:            request.Confidence,
		IncludeRouteHandlers:  true,
		IncludeMethodDispatch: true,
	}}, nil
}

// traverse performs bounded breadth-first traversal.
func traverse(ctx context.Context, reader graph_store.ContextNodeReader, source edgeSource, start *basetypes.Node, request Request) (Result, error) {
	result := Result{Nodes: []*basetypes.Node{start}}
	visited := map[string]bool{start.ID: true}
	frontier := []string{start.ID}
	for depth := 0; depth < request.MaxDepth && len(frontier) > 0; depth++ {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		next, truncated, err := expandFrontier(ctx, reader, source, frontier, visited, &result, request)
		if err != nil {
			return Result{}, err
		}
		result.Depth = depth + 1
		if truncated {
			result.Truncated = true
			return result, nil
		}
		frontier = next
	}
	result.Truncated = len(frontier) > 0
	return result, nil
}

// expandFrontier visits one breadth-first traversal layer.
func expandFrontier(ctx context.Context, reader graph_store.ContextNodeReader, source edgeSource, frontier []string, visited map[string]bool, result *Result, request Request) ([]string, bool, error) {
	next := make([]string, 0)
	for _, nodeID := range frontier {
		edges, err := adjacentEdges(ctx, source, nodeID, request.Direction)
		if err != nil {
			return nil, false, err
		}
		for _, edge := range edges {
			result.Edges = append(result.Edges, edge)
			nextID := adjacentNodeID(edge, nodeID, request.Direction)
			if visited[nextID] {
				continue
			}
			if len(result.Nodes) >= request.MaxNodes {
				return next, true, nil
			}
			visited[nextID] = true
			next = append(next, nextID)
			node, err := reader.GetNodeContext(ctx, nextID)
			if err != nil {
				return nil, false, err
			}
			if node != nil {
				result.Nodes = append(result.Nodes, node)
			}
		}
	}
	return next, false, nil
}

// adjacentEdges selects adjacency reads for the requested direction.
func adjacentEdges(ctx context.Context, source edgeSource, nodeID string, direction TraversalDirection) ([]*basetypes.Edge, error) {
	if direction == DirectionForward {
		return source.Outgoing(ctx, nodeID)
	}
	if direction == DirectionBackward {
		return source.Incoming(ctx, nodeID)
	}
	outgoing, err := source.Outgoing(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	incoming, err := source.Incoming(ctx, nodeID)
	return append(outgoing, incoming...), err
}

// adjacentNodeID returns the next endpoint for a traversed edge.
func adjacentNodeID(edge *basetypes.Edge, nodeID string, direction TraversalDirection) string {
	if direction == DirectionBackward {
		return edge.From
	}
	if direction == DirectionBoth && edge.From != nodeID {
		return edge.From
	}
	return edge.To
}
