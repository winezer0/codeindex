package graphquery

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// RouteProjector derives route-to-handler dispatch edges from Provides edges.
type RouteProjector struct {
	reader graph_store.Reader
}

// NewRouteProjector creates a route relation projector over reader.
func NewRouteProjector(reader graph_store.Reader) *RouteProjector {
	return &RouteProjector{reader: reader}
}

// Outgoing returns route-to-provider edges derived from provider-to-route edges.
func (p *RouteProjector) Outgoing(_ context.Context, nodeID string, policy Policy) []*basetypes.Edge {
	if p == nil || p.reader == nil || !policy.IncludeRoutes {
		return nil
	}
	node := p.reader.GetNode(nodeID)
	if !isRouteNode(node) {
		return nil
	}
	return projectRouteEdges(p.reader.GetInEdges(nodeID), nodeID)
}

// Incoming returns route-to-provider edges when walking backwards from a provider.
func (p *RouteProjector) Incoming(_ context.Context, nodeID string, policy Policy) []*basetypes.Edge {
	if p == nil || p.reader == nil || !policy.IncludeRoutes {
		return nil
	}
	return projectRouteEdges(p.reader.GetOutEdges(nodeID), nodeID)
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
