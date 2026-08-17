package graphquery

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// RouteProjector derives route-to-handler dispatch edges from Provides edges.
type RouteProjector struct {
	reader graph_store.ContextGraphReader
}

// NewContextRouteProjector creates a route projector over the strict reader.
func NewContextRouteProjector(reader graph_store.ContextQueryReader) *RouteProjector {
	return &RouteProjector{reader: reader}
}

// NewRouteProjector is the primary constructor name.
func NewRouteProjector(reader graph_store.ContextQueryReader) *RouteProjector {
	return NewContextRouteProjector(reader)
}

// Outgoing returns route-to-provider edges derived from provider-to-route edges.
func (p *RouteProjector) Outgoing(ctx context.Context, nodeID string, policy Policy) []*basetypes.Edge {
	edges, _ := p.OutgoingContext(ctx, nodeID, policy)
	return edges
}

// OutgoingContext derives route-to-provider edges with context propagation.
func (p *RouteProjector) OutgoingContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	if p == nil || p.reader == nil || !policy.IncludeRoutes {
		return nil, nil
	}
	var node *basetypes.Node
	var err error
	node, err = p.reader.GetNodeContext(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	if !isRouteNode(node) {
		return nil, nil
	}
	edges, err := p.reader.GetInEdgesContext(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	return projectRouteEdges(edges, nodeID), nil
}

// Incoming returns route-to-provider edges when walking backwards from a provider.
func (p *RouteProjector) Incoming(ctx context.Context, nodeID string, policy Policy) []*basetypes.Edge {
	edges, _ := p.IncomingContext(ctx, nodeID, policy)
	return edges
}

// IncomingContext derives provider-to-route edges with context propagation.
func (p *RouteProjector) IncomingContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	if p == nil || p.reader == nil || !policy.IncludeRoutes {
		return nil, nil
	}
	edges, err := p.reader.GetOutEdgesContext(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	return projectRouteEdges(edges, nodeID), nil
}

func projectRouteEdges(edges []*basetypes.Edge, endpoint string) []*basetypes.Edge {
	out := make([]*basetypes.Edge, 0, len(edges))
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeProvides {
			continue
		}
		if edge.To == endpoint {
			if edge.From == "" {
				continue
			}
			out = append(out, derivedRouteEdge(edge.To, edge.From, edge))
			continue
		}
		if edge.From == endpoint {
			out = append(out, derivedRouteEdge(edge.To, edge.From, edge))
		}
	}
	return out
}

func isRouteNode(node *basetypes.Node) bool {
	if node == nil || node.Kind != basetypes.KindContract {
		return false
	}
	contractType, _ := node.Meta[basetypes.MetaContractType].(string)
	return contractType != "" || node.Source != ""
}

func derivedRouteEdge(routeID, handlerID string, source *basetypes.Edge) *basetypes.Edge {
	confidence := source.Confidence
	if confidence == 0 {
		confidence = 0.9
	}
	return &basetypes.Edge{
		From:            routeID,
		To:              handlerID,
		Kind:            basetypes.EdgeRouteDispatches,
		Source:          source.Source,
		SourceFile:      source.SourceFile,
		Line:            source.Line,
		Confidence:      confidence,
		ConfidenceLabel: basetypes.ConfidenceLabelFor(basetypes.EdgeRouteDispatches, confidence),
		Origin:          source.Origin,
		Via:             basetypes.ViaRouteProjection,
		Meta:            map[string]any{basetypes.MetaDerivedFrom: basetypes.EdgeProvides},
	}
}
