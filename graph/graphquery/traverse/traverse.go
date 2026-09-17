package traverse

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

type edgeSource interface {
	Outgoing(context.Context, string) ([]*basetypes.Edge, error)
	Incoming(context.Context, string) ([]*basetypes.Edge, error)
}

type persistedEdgeSource struct {
	reader graph_store.ContextEdgeReader
	filter FilterOptions
}

// Outgoing returns filtered persisted outgoing edges.
func (s persistedEdgeSource) Outgoing(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	return FilterOutEdgesContext(ctx, s.reader, id, s.filter)
}

// Incoming returns filtered persisted incoming edges.
func (s persistedEdgeSource) Incoming(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	return FilterInEdgesContext(ctx, s.reader, id, s.filter)
}

type projectedEdgeSource struct {
	engine *Engine
	policy Policy
}

type traversal struct {
	reader  graph_store.ContextNodeReader
	source  edgeSource
	request Request
	visited map[string]bool
	result  Result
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
	request.Budget = request.Budget.WithDefaults(Budget{
		MaxDepth: defaultMaxDepth, MaxNodes: defaultMaxNodes,
		MaxEdges: defaultMaxEdges, MaxFanout: defaultMaxFanout,
	})
	if request.Direction == "" {
		request.Direction = DirectionOutgoing
	}
	if request.ProjectionMode == "" {
		request.ProjectionMode = querypolicy.ProjectionPersistedOnly
	}
	return request
}

// validateRequest rejects unsupported traversal modes.
func validateRequest(request Request) error {
	switch request.Direction {
	case DirectionOutgoing, DirectionIncoming, DirectionBoth:
	default:
		return fmt.Errorf("traverse: unsupported direction %q", request.Direction)
	}
	switch request.ProjectionMode {
	case querypolicy.ProjectionPersistedOnly, querypolicy.ProjectionEnabled:
		return nil
	default:
		return fmt.Errorf("traverse: unsupported projection mode %q", request.ProjectionMode)
	}
}

// newEdgeSource selects persisted or projected adjacency reads.
func newEdgeSource(ctx context.Context, reader graph_store.ContextQueryReader, request Request) (edgeSource, error) {
	filter := FilterOptions{AllowedKinds: request.EdgeKinds, Confidence: request.Confidence}
	if request.ProjectionMode == querypolicy.ProjectionPersistedOnly {
		return persistedEdgeSource{reader: reader, filter: filter}, nil
	}
	engine, err := NewEngine(ctx, reader)
	if err != nil {
		return nil, err
	}
	return projectedEdgeSource{engine: engine, policy: Policy{
		Budget:                Budget{MaxFanout: request.Budget.MaxFanout + 1},
		AllowedKinds:          request.EdgeKinds,
		Confidence:            request.Confidence,
		IncludeRouteHandlers:  true,
		IncludeMethodDispatch: true,
	}}, nil
}

// traverse performs bounded breadth-first traversal.
func traverse(ctx context.Context, reader graph_store.ContextNodeReader, source edgeSource, start *basetypes.Node, request Request) (Result, error) {
	state := traversal{
		reader: reader, source: source, request: request,
		visited: map[string]bool{start.ID: true}, result: Result{Nodes: []*basetypes.Node{start}},
	}
	frontier := []string{start.ID}
	for depth := 0; depth < request.Budget.MaxDepth && len(frontier) > 0; depth++ {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		next, truncated, err := state.expandFrontier(ctx, frontier)
		if err != nil {
			return Result{}, err
		}
		state.result.Truncation.Depth = depth + 1
		if truncated {
			state.result.Truncation.Truncated = true
			return finalizeResult(state.result), nil
		}
		frontier = next
	}
	if len(frontier) > 0 {
		hasNext, err := state.hasNextHop(ctx, frontier)
		if err != nil {
			return Result{}, err
		}
		if hasNext {
			state.result.Truncation.Truncated = true
			appendTruncationReason(&state.result.Truncation, graphquery.TruncationMaxDepth)
		}
	}
	return finalizeResult(state.result), nil
}

// finalizeResult attaches common bounded-query diagnostics.
func finalizeResult(result Result) Result {
	result.Truncation.ScannedNodes = len(result.Nodes)
	return result
}

// expandFrontier visits one breadth-first traversal layer.
func (t *traversal) expandFrontier(ctx context.Context, frontier []string) ([]string, bool, error) {
	next := make([]string, 0)
	for _, nodeID := range frontier {
		edges, err := adjacentEdges(ctx, t.source, nodeID, t.request.Direction)
		if err != nil {
			return nil, false, err
		}
		for index, edge := range edges {
			fanoutExceeded := index >= t.request.Budget.MaxFanout
			if !t.consumeEdgeScan() {
				if fanoutExceeded {
					appendTruncationReason(&t.result.Truncation, graphquery.TruncationMaxFanout)
				}
				return next, true, nil
			}
			if fanoutExceeded {
				t.result.Truncation.Truncated = true
				appendTruncationReason(&t.result.Truncation, graphquery.TruncationMaxFanout)
				break
			}
			nextID := adjacentNodeID(edge, nodeID, t.request.Direction)
			if t.visited[nextID] {
				t.result.Edges = append(t.result.Edges, edge)
				continue
			}
			node, err := t.reader.GetNodeContext(ctx, nextID)
			if err != nil {
				return nil, false, err
			}
			if node == nil {
				continue
			}
			if len(t.result.Nodes) >= t.request.Budget.MaxNodes {
				appendTruncationReason(&t.result.Truncation, graphquery.TruncationMaxNodes)
				return next, true, nil
			}
			t.visited[nextID] = true
			next = append(next, nextID)
			t.result.Nodes = append(t.result.Nodes, node)
			t.result.Edges = append(t.result.Edges, edge)
		}
	}
	return next, false, nil
}

// hasNextHop reports whether the depth boundary hides an unvisited node.
func (t *traversal) hasNextHop(ctx context.Context, frontier []string) (bool, error) {
	for _, nodeID := range frontier {
		edges, err := adjacentEdges(ctx, t.source, nodeID, t.request.Direction)
		if err != nil {
			return false, err
		}
		for index, edge := range edges {
			allowed := t.consumeEdgeScan()
			if index >= t.request.Budget.MaxFanout {
				appendTruncationReason(&t.result.Truncation, graphquery.TruncationMaxFanout)
				return false, nil
			}
			nextID := adjacentNodeID(edge, nodeID, t.request.Direction)
			if t.visited[nextID] {
				if !allowed {
					return false, nil
				}
				continue
			}
			node, err := t.reader.GetNodeContext(ctx, nextID)
			if err != nil {
				return false, err
			}
			if node != nil {
				return true, nil
			}
			if !allowed {
				return false, nil
			}
		}
	}
	return false, nil
}

// consumeEdgeScan admits one edge inspection plus a single overflow sentinel.
func (t *traversal) consumeEdgeScan() bool {
	if t.result.Truncation.ScannedEdges > t.request.Budget.MaxEdges {
		return false
	}
	t.result.Truncation.ScannedEdges++
	if t.result.Truncation.ScannedEdges <= t.request.Budget.MaxEdges {
		return true
	}
	t.result.Truncation.Truncated = true
	appendTruncationReason(&t.result.Truncation, graphquery.TruncationMaxEdges)
	return false
}

// appendTruncationReason records a stable reason at most once.
func appendTruncationReason(truncation *graphquery.Truncation, reason string) {
	for _, existing := range truncation.Reasons {
		if existing == reason {
			return
		}
	}
	truncation.Reasons = append(truncation.Reasons, reason)
}

// adjacentEdges selects adjacency reads for the requested direction.
func adjacentEdges(ctx context.Context, source edgeSource, nodeID string, direction TraversalDirection) ([]*basetypes.Edge, error) {
	if direction == DirectionOutgoing {
		return source.Outgoing(ctx, nodeID)
	}
	if direction == DirectionIncoming {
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
	if direction == DirectionIncoming {
		return edge.From
	}
	if direction == DirectionBoth && edge.From != nodeID {
		return edge.From
	}
	return edge.To
}
