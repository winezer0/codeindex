package graphquery

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// GraphView merges persisted graph edges with optional query-time projections.
type GraphView struct {
	contextReader graph_store.ContextQueryReader
	projectors    []Projector
}

// NewContextGraphView creates a query view over the minimal context-only
// graph reader contract.
func NewContextGraphView(reader graph_store.ContextQueryReader, projectors ...Projector) *GraphView {
	if reader == nil {
		return &GraphView{}
	}
	return &GraphView{contextReader: reader, projectors: projectors}
}

// NewGraphView is the context-only graph view constructor. The old
// synchronous Reader-based overload was removed with the legacy interface.
func NewGraphView(reader graph_store.ContextQueryReader, projectors ...Projector) *GraphView {
	return NewContextGraphView(reader, projectors...)
}

// Outgoing returns edges that can be followed from nodeID.
func (v *GraphView) Outgoing(ctx context.Context, nodeID string, policy Policy) []*basetypes.Edge {
	edges, err := v.OutgoingContext(ctx, nodeID, policy)
	if err != nil {
		return nil
	}
	return edges
}

// OutgoingContext returns outgoing edges and preserves backend query errors.
func (v *GraphView) OutgoingContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	if v == nil || v.contextReader == nil {
		return nil, nil
	}
	edges, err := v.outgoingContext(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	edges = filterEdges(edges, policy)
	if policy.IncludeRoutes || policy.IncludeDispatch {
		for _, projector := range v.projectors {
			projected, projectErr := projectorOutgoing(ctx, projector, nodeID, policy)
			if projectErr != nil {
				return nil, projectErr
			}
			edges = append(edges, filterEdges(projected, policy)...)
		}
	}
	return uniqueEdges(edges), nil
}

// Incoming returns edges that can be followed backwards from nodeID.
func (v *GraphView) Incoming(ctx context.Context, nodeID string, policy Policy) []*basetypes.Edge {
	edges, err := v.IncomingContext(ctx, nodeID, policy)
	if err != nil {
		return nil
	}
	return edges
}

// IncomingContext returns incoming edges and preserves backend query errors.
func (v *GraphView) IncomingContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	if v == nil || v.contextReader == nil {
		return nil, nil
	}
	edges, err := v.incomingContext(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	edges = filterEdges(edges, policy)
	if policy.IncludeRoutes || policy.IncludeDispatch {
		for _, projector := range v.projectors {
			projected, projectErr := projectorIncoming(ctx, projector, nodeID, policy)
			if projectErr != nil {
				return nil, projectErr
			}
			edges = append(edges, filterEdges(projected, policy)...)
		}
	}
	return uniqueEdges(edges), nil
}

func projectorOutgoing(ctx context.Context, projector Projector, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	if contextProjector, ok := projector.(ContextProjector); ok {
		return contextProjector.OutgoingContext(ctx, nodeID, policy)
	}
	return projector.Outgoing(ctx, nodeID, policy), nil
}

func projectorIncoming(ctx context.Context, projector Projector, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	if contextProjector, ok := projector.(ContextProjector); ok {
		return contextProjector.IncomingContext(ctx, nodeID, policy)
	}
	return projector.Incoming(ctx, nodeID, policy), nil
}

// outgoing reads through the context-aware capability when the backend provides it.
func (v *GraphView) outgoing(ctx context.Context, nodeID string) []*basetypes.Edge {
	edges, _ := v.outgoingContext(ctx, nodeID)
	return edges
}

func (v *GraphView) outgoingContext(ctx context.Context, nodeID string) ([]*basetypes.Edge, error) {
	if v.contextReader != nil {
		return v.contextReader.GetOutEdgesContext(ctx, nodeID)
	}
	return nil, nil
}

// incoming reads through the context-aware capability when the backend provides it.
func (v *GraphView) incoming(ctx context.Context, nodeID string) []*basetypes.Edge {
	edges, _ := v.incomingContext(ctx, nodeID)
	return edges
}

func (v *GraphView) incomingContext(ctx context.Context, nodeID string) ([]*basetypes.Edge, error) {
	if v.contextReader != nil {
		return v.contextReader.GetInEdgesContext(ctx, nodeID)
	}
	return nil, nil
}

// ContextReader returns the context-aware query source. Legacy views may
// return nil because they were built from the deprecated Reader contract.
func (v *GraphView) ContextReader() graph_store.ContextQueryReader {
	if v == nil {
		return nil
	}
	return v.contextReader
}

func filterEdges(edges []*basetypes.Edge, policy Policy) []*basetypes.Edge {
	return FilterEdges(edges, filterOptions(policy))
}

func uniqueEdges(edges []*basetypes.Edge) []*basetypes.Edge {
	seen := make(map[string]struct{}, len(edges))
	out := make([]*basetypes.Edge, 0, len(edges))
	for _, edge := range edges {
		if edge == nil || edge.From == "" || edge.To == "" {
			continue
		}
		key := edgeKey(edge)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, edge)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return edgeKey(out[i]) < edgeKey(out[j])
	})
	return out
}

func edgeKey(edge *basetypes.Edge) string {
	// Query adjacency represents one logical relation, so a persisted edge and
	// its query-time projection with different Via values must collapse together.
	return edge.From + "\x00" + edge.To + "\x00" + string(edge.Kind)
}
