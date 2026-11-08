package valueendpoint

import (
	"context"
	"slices"
	"strings"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

const defaultDiscoveryDepth = 24

// NodeMatcher selects graph nodes that can act as value-flow endpoints.
type NodeMatcher func(*toolscontract.NodeInfo) bool

// SourceCandidate is a source node and its graph-derived return slots.
type SourceCandidate struct {
	Node          *toolscontract.NodeInfo
	ReturnIndexes []int
}

// SourceDiscovery records how a source candidate was reached from a root.
type SourceDiscovery struct {
	RootID        string
	SourceID      string
	ReturnIndexes []int
}

// SinkCandidate is a sink node and its graph-derived argument slots.
type SinkCandidate struct {
	Node            *toolscontract.NodeInfo
	ArgumentIndexes []int
}

// SinkDiscovery records how a sink candidate was reached from a root.
type SinkDiscovery struct {
	RootID          string
	SinkID          string
	ArgumentIndexes []int
}

// DiscoveryOptions bounds value endpoint discovery from selected roots.
type DiscoveryOptions struct {
	Depth      int
	MaxPaths   int
	Confidence toolscontract.ConfidenceFilter
}

// DiscoverSources finds matching value-producing nodes below non-contract roots.
func DiscoverSources(ctx context.Context, provider Source, roots []*toolscontract.NodeInfo, matcher NodeMatcher, options DiscoveryOptions) ([]SourceCandidate, []SourceDiscovery, error) {
	values, err := discoverValueCandidates(ctx, provider, roots, matcher, valueDiscoveryRequest{options: options, spec: endpointDiscoverySpec(true)})
	if err != nil {
		return nil, nil, err
	}
	candidates := make([]SourceCandidate, 0, len(values))
	discoveries := make([]SourceDiscovery, 0, len(values))
	for _, value := range values {
		indexes := sortedIndexes(value.indexes)
		candidates = append(candidates, SourceCandidate{Node: value.node, ReturnIndexes: indexes})
		discoveries = append(discoveries, SourceDiscovery{RootID: value.rootID, SourceID: value.node.ID, ReturnIndexes: append([]int(nil), indexes...)})
	}
	return candidates, discoveries, nil
}

// DiscoverSinks finds matching value-consuming nodes below non-contract roots.
func DiscoverSinks(ctx context.Context, provider Source, roots []*toolscontract.NodeInfo, matcher NodeMatcher, options DiscoveryOptions) ([]SinkCandidate, []SinkDiscovery, error) {
	values, err := discoverValueCandidates(ctx, provider, roots, matcher, valueDiscoveryRequest{options: options, spec: endpointDiscoverySpec(false)})
	if err != nil {
		return nil, nil, err
	}
	candidates := make([]SinkCandidate, 0, len(values))
	discoveries := make([]SinkDiscovery, 0, len(values))
	for _, value := range values {
		indexes := sortedIndexes(value.indexes)
		candidates = append(candidates, SinkCandidate{Node: value.node, ArgumentIndexes: indexes})
		discoveries = append(discoveries, SinkDiscovery{RootID: value.rootID, SinkID: value.node.ID, ArgumentIndexes: append([]int(nil), indexes...)})
	}
	return candidates, discoveries, nil
}

type valueDiscoverySpec struct {
	edgeKind basetypes.EdgeKind
	nodeID   func(*toolscontract.EdgeInfo) string
	slot     func(*toolscontract.EdgeInfo) (int, bool)
}

// endpointDiscoverySpec selects explicit persisted bindings for one endpoint role.
func endpointDiscoverySpec(sourceSide bool) valueDiscoverySpec {
	if sourceSide {
		return valueDiscoverySpec{edgeKind: basetypes.EdgeReturnsTo,
			nodeID: func(edge *toolscontract.EdgeInfo) string { return edge.From },
			slot:   func(edge *toolscontract.EdgeInfo) (int, bool) { return edge.ReturnPosition, edge.HasReturnPosition }}
	}
	return valueDiscoverySpec{edgeKind: basetypes.EdgeArgOf,
		nodeID: func(edge *toolscontract.EdgeInfo) string { return edge.To },
		slot:   func(edge *toolscontract.EdgeInfo) (int, bool) { return edge.ArgIndex, edge.HasArgIndex }}
}

type valueDiscoveryCandidate struct {
	node    *toolscontract.NodeInfo
	rootID  string
	indexes map[int]struct{}
}

type valueDiscoveryRequest struct {
	options DiscoveryOptions
	spec    valueDiscoverySpec
}

// discoverValueCandidates performs bounded endpoint discovery for both value directions.
func discoverValueCandidates(ctx context.Context, provider Source, roots []*toolscontract.NodeInfo, matcher NodeMatcher, request valueDiscoveryRequest) ([]valueDiscoveryCandidate, error) {
	options, spec := request.options, request.spec
	if provider == nil || len(roots) == 0 || matcher == nil || spec.nodeID == nil || spec.slot == nil {
		return nil, nil
	}
	depth := options.Depth
	if depth < 1 {
		depth = defaultDiscoveryDepth
	}
	maxPaths := options.MaxPaths
	if maxPaths < 1 {
		maxPaths = 100
	}
	collector := valueCollector{spec: spec, indexes: make(map[string]map[int]struct{}), nodes: make(map[string]*toolscontract.NodeInfo), roots: make(map[string]string)}
	for _, root := range roots {
		if root == nil || root.ID == "" || root.Kind == basetypes.KindContract {
			continue
		}
		subgraph, err := readContext(ctx, provider, toolscontract.GraphContextRequest{
			RootID:    root.ID,
			Direction: toolscontract.GraphContextForward, EdgeKinds: discoveryEdgeKinds(),
			Budget:     toolscontract.FlowQueryBudget{MaxNodes: 5000, MaxEdges: 10000, MaxDepth: depth, MaxPaths: maxPaths},
			Confidence: options.Confidence, IncludeProjections: false,
		})
		if err != nil {
			return nil, err
		}
		collector.collect(subgraph, root.ID, matcher)
	}
	result := make([]valueDiscoveryCandidate, 0, len(collector.order))
	for _, key := range collector.order {
		result = append(result, valueDiscoveryCandidate{node: collector.nodes[key], rootID: collector.roots[key], indexes: collector.indexes[key]})
	}
	return result, nil
}

type valueCollector struct {
	spec    valueDiscoverySpec
	indexes map[string]map[int]struct{}
	nodes   map[string]*toolscontract.NodeInfo
	roots   map[string]string
	order   []string
}

// collect retains root-specific identity and explicit bound slots from one public context.
func (collector *valueCollector) collect(subgraph *toolscontract.GraphContextResult, rootID string, matcher NodeMatcher) {
	if subgraph == nil {
		return
	}
	nodes := make(map[string]*toolscontract.NodeInfo, len(subgraph.Nodes))
	for _, node := range subgraph.Nodes {
		if node.ID != "" {
			nodes[node.ID] = &node
		}
	}
	for _, edge := range subgraph.Edges {
		if edge.Kind != collector.spec.edgeKind {
			continue
		}
		index, ok := collector.spec.slot(&edge)
		node := nodes[collector.spec.nodeID(&edge)]
		if !ok || node == nil || !matcher(node) {
			continue
		}
		key := rootID + "\x00" + node.ID + "\x00" + strings.TrimSpace(node.QualName)
		if _, exists := collector.indexes[key]; !exists {
			collector.order = append(collector.order, key)
			collector.indexes[key] = make(map[int]struct{})
			collector.nodes[key], collector.roots[key] = node, rootID
		}
		collector.indexes[key][index] = struct{}{}
	}
}

// discoveryEdgeKinds selects persisted call and value relations for endpoint discovery.
func discoveryEdgeKinds() []basetypes.EdgeKind {
	return []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeValueFlow, basetypes.EdgeArgOf, basetypes.EdgeReturnsTo, basetypes.EdgeCaptures, basetypes.EdgeSends, basetypes.EdgeRecvs}
}

// sortedIndexes detaches and orders explicitly observed slot positions.
func sortedIndexes(values map[int]struct{}) []int {
	result := make([]int, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	slices.Sort(result)
	return result
}
