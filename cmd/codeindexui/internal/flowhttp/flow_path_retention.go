package flowhttp

import (
	"errors"
	"fmt"
	"strings"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
)

const (
	flowPathRetentionSemanticDedup     = string(chaindedup.RetentionSemanticDedup)
	flowPathRetentionHighestConfidence = string(chaindedup.RetentionHighestConfidence)
	flowPathRetentionCoveredPathDedup  = string(chaindedup.RetentionCoveredPathDedup)
	flowPathRetentionNodeEdgeDedup     = string(chaindedup.RetentionNodeEdgeDedup)
	flowPathCandidateMultiplier        = 4
	flowPathCandidateLimit             = 500
)

// normalizeFlowPathRetention validates the public WebUI retention option.
func normalizeFlowPathRetention(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return flowPathRetentionSemanticDedup, nil
	}
	switch value {
	case flowPathRetentionSemanticDedup, flowPathRetentionHighestConfidence, flowPathRetentionCoveredPathDedup, flowPathRetentionNodeEdgeDedup:
		return value, nil
	default:
		return "", errors.New("invalid path_retention")
	}
}

// retainFlowPaths delegates WebUI path retention to the shared CodeIndex policy.
func retainFlowPaths(paths []flowPath, policy string) []flowPath {
	if len(paths) < 2 {
		return paths
	}
	candidates := make([]chaindedup.Candidate, len(paths))
	for index, path := range paths {
		candidates[index] = chaindedup.Candidate{
			Nodes:      flowPathNodeIDs(path),
			Edges:      flowPathEdgeKinds(path),
			Confidence: path.Confidence,
			State:      string(path.State),
			Priority:   flowPathClassificationRank(path.Classification),
			PathLength: len(path.Edges),
			StableKey:  flowPathStableKey(path),
			GroupKey:   fmt.Sprintf("%q:%q:%q", path.Direction, path.RootID, path.Classification),
			Relations:  flowCoverageRelations(path),
		}
	}
	indexes, err := chaindedup.Retain(candidates, chaindedup.RetentionPolicy(policy))
	if err != nil {
		return paths
	}
	retained := make([]flowPath, 0, len(indexes))
	for _, index := range indexes {
		retained = append(retained, paths[index])
	}
	return retained
}

// flowCoverageRelations maps HTTP relation fields to the shared semantic contract.
func flowCoverageRelations(path flowPath) []chaindedup.Relation {
	result := make([]chaindedup.Relation, len(path.Edges))
	for index, edge := range path.Edges {
		if edge == nil {
			continue
		}
		native := toolscontract.EdgeInfo{Kind: basetypes.EdgeKind(edge.Kind),
			TraversalDirection: edge.TraversalDirection, CallBoundaryKind: edge.CallBoundaryKind,
			CallReceiverMode: edge.CallReceiverMode, DynamicMechanism: edge.DynamicMechanism,
			DynamicExpression: edge.DynamicExpression, DynamicKey: edge.DynamicKey,
			DynamicKeyKind: edge.DynamicKeyKind, DynamicReceiver: edge.DynamicReceiver,
			ArgIndex: edge.ArgIndex, HasArgIndex: edge.HasArgIndex,
			ReturnPosition: edge.ReturnPosition, HasReturnPosition: edge.HasReturnPosition,
			TargetRelation: edge.TargetRelation,
		}
		if binding, ok := graphview.FrameworkBindingOf(edge); ok {
			native.SetFrameworkBinding(binding)
		}
		result[index] = chaindedup.Relation{Identity: native.CoverageIdentity(), Origin: edge.Origin, State: string(edge.State)}
	}
	return result
}

// flowPathCandidateBudget leaves room for semantic deduplication before display truncation.
func flowPathCandidateBudget(displayLimit int) int {
	return chaindedup.CandidateBudget(displayLimit, flowPathCandidateMultiplier, flowPathCandidateLimit)
}

// limitFlowPaths applies the requested display limit after path retention.
func limitFlowPaths(paths []flowPath, limit int) ([]flowPath, bool) {
	if len(paths) <= limit {
		return paths, false
	}
	return paths[:limit], true
}

// flowPathNodeIDs returns the ordered semantic node identity.
func flowPathNodeIDs(path flowPath) []string {
	result := make([]string, 0, len(path.Nodes))
	for _, node := range path.Nodes {
		if node != nil {
			result = append(result, node.ID)
		}
	}
	return result
}

// flowPathEdgeKinds returns the ordered edge semantics used by strict retention.
func flowPathEdgeKinds(path flowPath) []string {
	result := make([]string, 0, len(path.Edges))
	for _, edge := range path.Edges {
		if edge != nil {
			result = append(result, edge.Kind)
		}
	}
	return result
}

// flowPathClassificationRank prefers stronger evidence for duplicate paths.
func flowPathClassificationRank(classification string) int {
	switch classification {
	case basetypes.ValueProofVerified:
		return 0
	case basetypes.ValueProofCandidate:
		return 1
	case toolscontract.FlowPathExecutionOnly:
		return 2
	default:
		return 3
	}
}
