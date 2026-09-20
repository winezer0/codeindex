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

func (p *RouteHandlerProjector) Applies(policy Policy) bool {
	return p != nil && policy.IncludeRouteHandlers && policyAllowsProjection(policy, basetypes.EdgeRouteToHandler)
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
	result, err := p.OutgoingContextBatch(ctx, []string{nodeID}, policy)
	return result[nodeID], err
}

// OutgoingContextBatch derives route-to-handler edges for one frontier.
func (p *RouteHandlerProjector) OutgoingContextBatch(ctx context.Context, nodeIDs []string, policy Policy) (map[string][]*basetypes.Edge, error) {
	result := make(map[string][]*basetypes.Edge, len(nodeIDs))
	if p == nil || p.reader == nil || !policy.IncludeRouteHandlers {
		return result, nil
	}
	nodes, err := p.reader.GetNodesByIDsContext(ctx, nodeIDs)
	if err != nil {
		return nil, err
	}
	routeIDs := make([]string, 0, len(nodeIDs))
	for _, nodeID := range nodeIDs {
		if IsRouteNode(nodes[nodeID]) {
			routeIDs = append(routeIDs, nodeID)
		}
	}
	edges, err := graph_store.ReadInEdgesByNodeIDsStrict(ctx, p.reader, routeIDs)
	if err != nil {
		return nil, err
	}
	recordQueryWork(ctx, edgeMapSize(edges), 0, 0)
	for _, nodeID := range routeIDs {
		result[nodeID] = projectRouteEdges(edges[nodeID], nodeID)
	}
	return result, nil
}

// IncomingContext derives handler-to-route edges with context propagation.
func (p *RouteHandlerProjector) IncomingContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	result, err := p.IncomingContextBatch(ctx, []string{nodeID}, policy)
	return result[nodeID], err
}

// IncomingContextBatch derives handler-to-route lookup edges for one frontier.
func (p *RouteHandlerProjector) IncomingContextBatch(ctx context.Context, nodeIDs []string, policy Policy) (map[string][]*basetypes.Edge, error) {
	result := make(map[string][]*basetypes.Edge, len(nodeIDs))
	if p == nil || p.reader == nil || !policy.IncludeRouteHandlers {
		return result, nil
	}
	edges, err := graph_store.ReadOutEdgesByNodeIDsStrict(ctx, p.reader, nodeIDs)
	if err != nil {
		return nil, err
	}
	recordQueryWork(ctx, edgeMapSize(edges), 0, 0)
	for _, nodeID := range nodeIDs {
		result[nodeID] = projectRouteEdges(edges[nodeID], nodeID)
	}
	return result, nil
}
func projectRouteEdges(edges []*basetypes.Edge, endpoint string) []*basetypes.Edge {
	out := make([]*basetypes.Edge, 0, len(edges))
	indexes := make(map[string]int, len(edges))
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeProvides {
			continue
		}
		if edge.To == endpoint {
			if edge.From == "" {
				continue
			}
			projected := derivedRouteEdge(edge.To, edge.From, edge)
			out = appendProjectedRouteEdge(out, indexes, projected)
			continue
		}
		if edge.From == endpoint {
			projected := derivedRouteEdge(edge.To, edge.From, edge)
			out = appendProjectedRouteEdge(out, indexes, projected)
		}
	}
	return out
}

// appendProjectedRouteEdge keeps the strongest binding for one logical projection.
func appendProjectedRouteEdge(out []*basetypes.Edge, indexes map[string]int, edge *basetypes.Edge) []*basetypes.Edge {
	if edge == nil {
		return out
	}
	key := string(edge.Kind) + "\x00" + edge.From + "\x00" + edge.To
	if index, exists := indexes[key]; exists {
		current, _ := basetypes.FrameworkBindingFromMeta(out[index].Meta)
		candidate, _ := basetypes.FrameworkBindingFromMeta(edge.Meta)
		if !current.Valid() && candidate.Valid() {
			out[index] = edge
		}
		return out
	}
	indexes[key] = len(out)
	return append(out, edge)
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
	meta := map[string]any{basetypes.MetaDerivedFrom: basetypes.EdgeProvides}
	if binding, ok := basetypes.FrameworkBindingFromMeta(source.Meta); ok {
		binding.Kind = basetypes.FrameworkBindingRoute
		binding.SourceContractID = routeID
		binding.RuntimeEntryID = handlerID
		binding.TargetCallableID = handlerID
		meta = basetypes.ApplyFrameworkBinding(meta, binding)
	}
	return &basetypes.Edge{
		From:               routeID,
		To:                 handlerID,
		Kind:               basetypes.EdgeRouteToHandler,
		TargetModuleClass:  source.TargetModuleClass,
		ResolutionState:    source.ResolutionState,
		TargetRelation:     source.TargetRelation,
		ResolutionEvidence: source.ResolutionEvidence,
		CallBoundaryKind:   source.CallBoundaryKind,
		SourceFile:         source.SourceFile,
		Line:               source.Line,
		Origin:             source.Origin,
		Meta:               meta,
	}
}

// DerivedProjector exposes reducible capability, access, coverage, and
// cross-repository relations without writing duplicate edges to the graph.
type DerivedProjector struct {
	reader graph_store.ContextQueryReader
}

func (p *DerivedProjector) Applies(policy Policy) bool {
	return p != nil && policyAllowsProjection(policy, basetypes.EdgeAccessesField, basetypes.EdgeCoveredBy)
}

// newContextDerivedProjector creates a projector over authoritative facts.
func newContextDerivedProjector(reader graph_store.ContextQueryReader) *DerivedProjector {
	return &DerivedProjector{reader: reader}
}

// OutgoingContext returns derived edges starting at nodeID.
func (p *DerivedProjector) OutgoingContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	result, err := p.OutgoingContextBatch(ctx, []string{nodeID}, policy)
	return result[nodeID], err
}

// OutgoingContextBatch returns derived edges starting at one frontier.
func (p *DerivedProjector) OutgoingContextBatch(ctx context.Context, nodeIDs []string, _ Policy) (map[string][]*basetypes.Edge, error) {
	result := make(map[string][]*basetypes.Edge, len(nodeIDs))
	if p == nil || p.reader == nil {
		return result, nil
	}
	outgoing, err := graph_store.ReadOutEdgesByNodeIDsStrict(ctx, p.reader, nodeIDs)
	if err != nil {
		return nil, err
	}
	incoming, err := graph_store.ReadInEdgesByNodeIDsStrict(ctx, p.reader, nodeIDs)
	if err != nil {
		return nil, err
	}
	recordQueryWork(ctx, edgeMapSize(outgoing)+edgeMapSize(incoming), 0, 0)
	for _, nodeID := range nodeIDs {
		result[nodeID] = p.project(ctx, outgoing[nodeID], incoming[nodeID])
	}
	return result, nil
}

// IncomingContext returns derived edges ending at nodeID.
func (p *DerivedProjector) IncomingContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	result, err := p.IncomingContextBatch(ctx, []string{nodeID}, policy)
	return result[nodeID], err
}

// IncomingContextBatch returns derived edges ending at one frontier.
func (p *DerivedProjector) IncomingContextBatch(ctx context.Context, nodeIDs []string, _ Policy) (map[string][]*basetypes.Edge, error) {
	result := make(map[string][]*basetypes.Edge, len(nodeIDs))
	if p == nil || p.reader == nil {
		return result, nil
	}
	incoming, err := graph_store.ReadInEdgesByNodeIDsStrict(ctx, p.reader, nodeIDs)
	if err != nil {
		return nil, err
	}
	outgoing, err := graph_store.ReadOutEdgesByNodeIDsStrict(ctx, p.reader, nodeIDs)
	if err != nil {
		return nil, err
	}
	recordQueryWork(ctx, edgeMapSize(incoming)+edgeMapSize(outgoing), 0, 0)
	for _, nodeID := range nodeIDs {
		result[nodeID] = p.project(ctx, incoming[nodeID], outgoing[nodeID])
	}
	return result, nil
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
