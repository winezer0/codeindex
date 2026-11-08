package codeanchor

import (
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// bind separates precise evidence, traversal ownership, and TF carrier identity.
func bind(candidate Candidate, role rule.EndpointRole) Binding {
	result := Binding{
		Role:           role,
		LocationSource: candidate.LocationSource,
		EvidenceStatus: basetypes.ValueProofCandidate,
	}
	if candidate.MatchedNode != nil {
		result.MatchedNodeID = candidate.MatchedNode.ID
	}
	if candidate.CallableNode != nil && (candidate.LocationSource == StatusCallableFallback || basetypes.IsCallableNodeKind(basetypes.NodeKind(candidate.CallableNode.Kind))) {
		result.TraversalNodeID = candidate.CallableNode.ID
	}
	if result.TraversalNodeID == "" && candidate.MatchedNode != nil && basetypes.IsCallableNodeKind(basetypes.NodeKind(candidate.MatchedNode.Kind)) {
		result.TraversalNodeID = candidate.MatchedNode.ID
	}
	if candidate.IsValueNode && candidate.MatchedNode != nil {
		result.CarrierNodeID = candidate.MatchedNode.ID
	}
	if result.MatchedNodeID == "" && result.TraversalNodeID == "" {
		result.EvidenceStatus = StatusCodeOnly
		result.GapCodes = []string{StatusCodeOnly}
	}
	if result.TraversalNodeID == "" && result.EvidenceStatus != StatusCodeOnly {
		result.EvidenceStatus = toolscontract.FlowPathExecutionOnly
		result.GapCodes = []string{GapTraversalNodeMissing}
	}
	return result
}
