package traverse

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// RouteHandlerProjector derives route-to-handler edges from Provides edges.
type RouteHandlerProjector struct {
	reader graph_store.ContextGraphReader
}

// newContextRouteHandlerProjector creates a route-handler projector over the strict reader.
func newContextRouteHandlerProjector(reader graph_store.ContextQueryReader) *RouteHandlerProjector {
	return &RouteHandlerProjector{reader: reader}
}

// NewRouteHandlerProjector creates a route-to-handler projector.
func NewRouteHandlerProjector(reader graph_store.ContextQueryReader) *RouteHandlerProjector {
	return newContextRouteHandlerProjector(reader)
}

// OutgoingContext derives route-to-handler edges with context propagation.
func (p *RouteHandlerProjector) OutgoingContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	if p == nil || p.reader == nil || !policy.IncludeRouteHandlers {
		return nil, nil
	}
	var node *basetypes.Node
	var err error
	node, err = p.reader.GetNodeContext(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	if !IsRouteNode(node) {
		return nil, nil
	}
	edges, err := graph_store.ReadInEdgesStrict(ctx, p.reader, nodeID)
	if err != nil {
		return nil, err
	}
	return projectRouteEdges(edges, nodeID), nil
}

// IncomingContext derives handler-to-route edges with context propagation.
func (p *RouteHandlerProjector) IncomingContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	if p == nil || p.reader == nil || !policy.IncludeRouteHandlers {
		return nil, nil
	}
	edges, err := graph_store.ReadOutEdgesStrict(ctx, p.reader, nodeID)
	if err != nil {
		return nil, err
	}
	return projectRouteEdges(edges, nodeID), nil
}
func projectRouteEdges(edges []*basetypes.Edge, endpoint string) []*basetypes.Edge {
	out := make([]*basetypes.Edge, 0, len(edges))
	seen := make(map[string]struct{}, len(edges))
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeProvides {
			continue
		}
		if edge.To == endpoint {
			if edge.From == "" {
				continue
			}
			projected := derivedRouteEdge(edge.To, edge.From, edge)
			if addProjectedRouteEdge(seen, projected) {
				out = append(out, projected)
			}
			continue
		}
		if edge.From == endpoint {
			projected := derivedRouteEdge(edge.To, edge.From, edge)
			if addProjectedRouteEdge(seen, projected) {
				out = append(out, projected)
			}
		}
	}
	return out
}

// addProjectedRouteEdge suppresses duplicate dynamic reverse edges by logical identity.
func addProjectedRouteEdge(seen map[string]struct{}, edge *basetypes.Edge) bool {
	if edge == nil {
		return false
	}
	key := string(edge.Kind) + "\x00" + edge.From + "\x00" + edge.To
	if _, exists := seen[key]; exists {
		return false
	}
	seen[key] = struct{}{}
	return true
}

// IsRouteNode reports whether a node is a dispatchable route endpoint.
func IsRouteNode(node *basetypes.Node) bool {
	if node == nil {
		return false
	}
	if node.Kind == basetypes.KindEvent {
		return node.Meta != nil && node.Meta[basetypes.MetaEventKind] == basetypes.EventKindRoute
	}
	if node.Kind != basetypes.KindContract {
		return false
	}
	contractType, _ := node.Meta[basetypes.MetaContractType].(string)
	if contractType == "" {
		contractType, _ = node.Meta[basetypes.MetaType].(string)
	}
	role, _ := node.Meta[basetypes.MetaRole].(string)
	return isDispatchableRouteContract(contractType) && (role == "" || role == string(basetypes.ContractRoleProvider))
}
func isDispatchableRouteContract(contractType string) bool {
	switch contractType {
	case basetypes.ContractHTTP, basetypes.ContractGRPC, basetypes.ContractGraphQL,
		basetypes.ContractWS, basetypes.ContractThrift:
		return true
	default:
		return false
	}
}
func derivedRouteEdge(routeID, handlerID string, source *basetypes.Edge) *basetypes.Edge {
	return &basetypes.Edge{
		From:               routeID,
		To:                 handlerID,
		Kind:               basetypes.EdgeRouteToHandler,
		TargetModuleClass:  source.TargetModuleClass,
		ResolutionState:    source.ResolutionState,
		TargetRelation:     source.TargetRelation,
		ResolutionEvidence: source.ResolutionEvidence,
		BoundaryKind:       source.BoundaryKind,
		SourceFile:         source.SourceFile,
		Line:               source.Line,
		Origin:             source.Origin,
		Meta:               map[string]any{basetypes.MetaDerivedFrom: basetypes.EdgeProvides},
	}
}

// DerivedProjector exposes reducible capability, access, coverage, and
// cross-repository relations without writing duplicate edges to the graph.
type DerivedProjector struct {
	reader graph_store.ContextQueryReader
}

// newContextDerivedProjector creates a projector over authoritative facts.
func newContextDerivedProjector(reader graph_store.ContextQueryReader) *DerivedProjector {
	return &DerivedProjector{reader: reader}
}

// OutgoingContext returns derived edges starting at nodeID.
func (p *DerivedProjector) OutgoingContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	if p == nil || p.reader == nil {
		return nil, nil
	}
	outgoing, err := graph_store.ReadOutEdgesStrict(ctx, p.reader, nodeID)
	if err != nil {
		return nil, err
	}
	incoming, err := graph_store.ReadInEdgesStrict(ctx, p.reader, nodeID)
	if err != nil {
		return nil, err
	}
	return p.project(ctx, outgoing, incoming), nil
}

// IncomingContext returns derived edges ending at nodeID.
func (p *DerivedProjector) IncomingContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	if p == nil || p.reader == nil {
		return nil, nil
	}
	incoming, err := graph_store.ReadInEdgesStrict(ctx, p.reader, nodeID)
	if err != nil {
		return nil, err
	}
	outgoing, err := graph_store.ReadOutEdgesStrict(ctx, p.reader, nodeID)
	if err != nil {
		return nil, err
	}
	return p.project(ctx, incoming, outgoing), nil
}
func (p *DerivedProjector) project(ctx context.Context, primary, opposite []*basetypes.Edge) []*basetypes.Edge {
	result := make([]*basetypes.Edge, 0)
	seen := make(map[string]struct{}, len(primary)+len(opposite))
	for _, edge := range primary {
		if edge == nil {
			continue
		}
		switch edge.Kind {
		case basetypes.EdgeReads, basetypes.EdgeWrites:
			if p.isFieldTarget(ctx, edge.To) {
				result = appendDerivedEdge(result, seen, derivedFactEdge(edge, edge.From, edge.To, basetypes.EdgeAccessesField))
			}
		}
	}
	for _, edge := range opposite {
		if edge == nil || edge.Kind != basetypes.EdgeTests {
			continue
		}
		result = appendDerivedEdge(result, seen, derivedFactEdge(edge, edge.To, edge.From, basetypes.EdgeCoveredBy))
	}
	return result
}
func (p *DerivedProjector) isFieldTarget(ctx context.Context, nodeID string) bool {
	node, err := p.reader.GetNodeContext(ctx, nodeID)
	return err == nil && node != nil && node.Kind == basetypes.KindField
}
func derivedFactEdge(source *basetypes.Edge, from, to string, kind basetypes.EdgeKind) *basetypes.Edge {
	clone := *source
	clone.From, clone.To, clone.Kind, clone.Vias = from, to, kind, nil
	clone.Meta = map[string]any{basetypes.MetaDerivedFrom: source.Kind}
	return &clone
}

// appendDerivedEdge appends one logical projection edge and suppresses duplicates.
func appendDerivedEdge(result []*basetypes.Edge, seen map[string]struct{}, edge *basetypes.Edge) []*basetypes.Edge {
	if edge == nil {
		return result
	}
	key := string(edge.Kind) + "\x00" + edge.From + "\x00" + edge.To
	if _, exists := seen[key]; exists {
		return result
	}
	seen[key] = struct{}{}
	return append(result, edge)
}
