package graphquery

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/edgequery"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// GraphView merges persisted graph edges with optional query-time projections.
type GraphView struct {
	reader     graph_store.Reader
	projectors []Projector
}

// NewGraphView creates a read-only query view over an existing graph reader.
func NewGraphView(reader graph_store.Reader, projectors ...Projector) *GraphView {
	return &GraphView{reader: reader, projectors: projectors}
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
	if v == nil || v.reader == nil {
		return nil, nil
	}
	edges, err := v.outgoingContext(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	edges = edgequery.FilterEdges(edges, edgequery.FilterOptions{
		IncludeSpeculative: policy.IncludeSpeculative,
		MinConfidence:      policy.MinConfidence,
	})
	edges = filterKinds(edges, policy)
	if policy.IncludeRoutes || policy.IncludeDispatch {
		for _, projector := range v.projectors {
			edges = append(edges, filterKinds(projector.Outgoing(ctx, nodeID, policy), policy)...)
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
	if v == nil || v.reader == nil {
		return nil, nil
	}
	edges, err := v.incomingContext(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	edges = edgequery.FilterEdges(edges, edgequery.FilterOptions{
		IncludeSpeculative: policy.IncludeSpeculative,
		MinConfidence:      policy.MinConfidence,
	})
	edges = filterKinds(edges, policy)
	if policy.IncludeRoutes || policy.IncludeDispatch {
		for _, projector := range v.projectors {
			edges = append(edges, filterKinds(projector.Incoming(ctx, nodeID, policy), policy)...)
		}
	}
	return uniqueEdges(edges), nil
}

// outgoing reads through the context-aware capability when the backend provides it.
func (v *GraphView) outgoing(ctx context.Context, nodeID string) []*basetypes.Edge {
	edges, _ := v.outgoingContext(ctx, nodeID)
	return edges
}

func (v *GraphView) outgoingContext(ctx context.Context, nodeID string) ([]*basetypes.Edge, error) {
	if reader, ok := v.reader.(graph_store.ContextReader); ok {
		return reader.GetOutEdgesContext(ctx, nodeID)
	}
	return v.reader.GetOutEdges(nodeID), nil
}

// incoming reads through the context-aware capability when the backend provides it.
func (v *GraphView) incoming(ctx context.Context, nodeID string) []*basetypes.Edge {
	edges, _ := v.incomingContext(ctx, nodeID)
	return edges
}

func (v *GraphView) incomingContext(ctx context.Context, nodeID string) ([]*basetypes.Edge, error) {
	if reader, ok := v.reader.(graph_store.ContextReader); ok {
		return reader.GetInEdgesContext(ctx, nodeID)
	}
	return v.reader.GetInEdges(nodeID), nil
}

// Reader returns the underlying read-only graph source.
func (v *GraphView) Reader() graph_store.Reader {
	if v == nil {
		return nil
	}
	return v.reader
}

func filterKinds(edges []*basetypes.Edge, policy Policy) []*basetypes.Edge {
	if len(policy.AllowedKinds) == 0 {
		return edges
	}
	allowed := make(map[basetypes.EdgeKind]struct{}, len(policy.AllowedKinds))
	for _, kind := range policy.AllowedKinds {
		allowed[kind] = struct{}{}
	}
	out := make([]*basetypes.Edge, 0, len(edges))
	for _, edge := range edges {
		if edge != nil {
			if _, ok := allowed[edge.Kind]; ok {
				out = append(out, edge)
			}
		}
	}
	return out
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
