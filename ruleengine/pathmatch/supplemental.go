package pathmatch

import (
	"slices"

	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// AcceptSupplemental checks detached query paths against the original rule traversal policy.
// Endpoint identities and slots must already be bound by the caller's original match.
func AcceptSupplemental(current *rule.Rule, path toolscontract.GraphPath, nodes map[string]*toolscontract.NodeInfo) bool {
	options, err := compileOptions(current, toolscontract.FlowQueryOptions{MaxDepth: MaxFlowDepth})
	if err != nil || path.Truncated || len(path.Edges) == 0 || len(path.Edges) > options.MaxDepth {
		return false
	}
	if _, err := toolscontract.EvidencePathID(path); err != nil {
		return false
	}
	if path.Classification != toolscontract.FlowPathVerified && path.Classification != toolscontract.FlowPathExecutionOnly {
		return false
	}
	if current.Mode == rule.ModeTF && path.Classification != toolscontract.FlowPathVerified {
		return false
	}
	kinds := options.EdgeKinds
	if len(kinds) == 0 {
		kinds = basetypes.FlowKinds(options.Profile)
	}
	edges := make([]*toolscontract.EdgeInfo, len(path.Edges))
	for index := range path.Edges {
		edge := &path.Edges[index]
		if !slices.Contains(kinds, edge.Kind) || len(options.Confidence.Origins) > 0 && !slices.Contains(options.Confidence.Origins, edge.Origin) {
			return false
		}
		if nodes[edge.From] == nil || nodes[edge.To] == nil {
			return false
		}
		if edge.ResolutionState != "" && !slices.Contains(options.Confidence.States, edge.ResolutionState) {
			return false
		}
		edges[index] = edge
	}
	return !AnnotatePath(AnnotationRequest{Edges: edges, Nodes: nodes, Sanitizers: current.Sanitizers}).Sanitized
}
