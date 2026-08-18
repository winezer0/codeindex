package graphquery

import (
	"context"
	"strings"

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

// DerivedProjector exposes reducible capability, access, coverage, and
// cross-repository relations without writing duplicate edges to the graph.
type DerivedProjector struct {
	reader graph_store.ContextQueryReader
}

// NewContextDerivedProjector creates a projector over authoritative facts.
func NewContextDerivedProjector(reader graph_store.ContextQueryReader) *DerivedProjector {
	return &DerivedProjector{reader: reader}
}

// OutgoingContext returns derived edges starting at nodeID.
func (p *DerivedProjector) OutgoingContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	if p == nil || p.reader == nil {
		return nil, nil
	}
	outgoing, err := p.reader.GetOutEdgesContext(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	incoming, err := p.reader.GetInEdgesContext(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	return p.project(ctx, outgoing, incoming, true), nil
}

// IncomingContext returns derived edges ending at nodeID.
func (p *DerivedProjector) IncomingContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	if p == nil || p.reader == nil {
		return nil, nil
	}
	incoming, err := p.reader.GetInEdgesContext(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	outgoing, err := p.reader.GetOutEdgesContext(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	return p.project(ctx, incoming, outgoing, false), nil
}

func (p *DerivedProjector) project(ctx context.Context, primary, opposite []*basetypes.Edge, outgoing bool) []*basetypes.Edge {
	result := make([]*basetypes.Edge, 0)
	for _, edge := range primary {
		if edge == nil {
			continue
		}
		switch edge.Kind {
		case basetypes.EdgeReads, basetypes.EdgeWrites:
			if p.isFieldTarget(ctx, edge.To) {
				result = append(result, derivedFactEdge(edge, edge.From, edge.To, basetypes.EdgeAccessesField, "query-access"))
			}
		case basetypes.EdgeCalls:
			if p.isProcessTarget(ctx, edge.To) {
				result = append(result, derivedFactEdge(edge, edge.From, edge.To, basetypes.EdgeExecutesProcess, "query-capability"))
			}
		case basetypes.EdgeImplements, basetypes.EdgeExtends:
			if edge.CrossRepo {
				kind := basetypes.EdgeCrossRepoImplements
				if edge.Kind == basetypes.EdgeExtends {
					kind = basetypes.EdgeCrossRepoExtends
				}
				result = append(result, derivedFactEdge(edge, edge.From, edge.To, kind, "query-cross-repo"))
			}
		}
		if edge.Kind == basetypes.EdgeCalls && edge.CrossRepo {
			result = append(result, derivedFactEdge(edge, edge.From, edge.To, basetypes.EdgeCrossRepoCalls, "query-cross-repo"))
		}
	}
	for _, edge := range opposite {
		if edge == nil || edge.Kind != basetypes.EdgeTests {
			continue
		}
		if outgoing {
			result = append(result, derivedFactEdge(edge, edge.To, edge.From, basetypes.EdgeCoveredBy, "query-coverage"))
		} else {
			result = append(result, derivedFactEdge(edge, edge.To, edge.From, basetypes.EdgeCoveredBy, "query-coverage"))
		}
	}
	return result
}

func (p *DerivedProjector) isProcessTarget(ctx context.Context, nodeID string) bool {
	node, err := p.reader.GetNodeContext(ctx, nodeID)
	if err != nil || node == nil {
		return false
	}
	return isProcessCapabilityNode(node)
}

func (p *DerivedProjector) isFieldTarget(ctx context.Context, nodeID string) bool {
	node, err := p.reader.GetNodeContext(ctx, nodeID)
	return err == nil && node != nil && node.Kind == basetypes.KindField
}

func isProcessCapabilityNode(node *basetypes.Node) bool {
	if node == nil {
		return false
	}
	qualified := strings.ToLower(strings.TrimSpace(node.QualName))
	pkg := strings.ToLower(strings.TrimSpace(node.PkgName))
	name := strings.ToLower(strings.TrimSpace(node.Name))
	if _, ok := processCapabilityQualNames[qualified]; ok {
		return true
	}
	if _, ok := processCapabilityPackages[pkg]; ok {
		_, ok = processCapabilityNames[name]
		return ok
	}
	return false
}

var processCapabilityQualNames = map[string]struct{}{
	"os/exec.command": {}, "os/exec.commandcontext": {},
	"runtime.exec": {}, "java.lang.runtime.exec": {},
	"subprocess.run": {}, "subprocess.call": {}, "subprocess.popen": {},
	"os.system": {}, "os.popen": {}, "child_process.exec": {},
	"child_process.execfile": {}, "child_process.spawn": {},
}

var processCapabilityPackages = map[string]struct{}{
	"os/exec": {}, "subprocess": {}, "child_process": {}, "java.lang": {},
}

var processCapabilityNames = map[string]struct{}{
	"command": {}, "commandcontext": {}, "exec": {}, "execfile": {},
	"spawn": {}, "run": {}, "call": {}, "popen": {}, "system": {},
}

func derivedFactEdge(source *basetypes.Edge, from, to string, kind basetypes.EdgeKind, via string) *basetypes.Edge {
	clone := *source
	clone.From, clone.To, clone.Kind, clone.Via = from, to, kind, via
	clone.Meta = map[string]any{basetypes.MetaDerivedFrom: source.Kind}
	clone.ConfidenceLabel = basetypes.ConfidenceLabelFor(kind, clone.Confidence)
	return &clone
}
