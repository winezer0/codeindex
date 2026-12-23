package engine

import (
	"math"
	"strings"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	types "github.com/winezer0/codeindex/ruleengine/finding"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/parser/basetypes"
)

// PathRetentionPolicy controls how equivalent graph paths are retained.
type PathRetentionPolicy string

const (
	PathRetentionSemanticDedup     PathRetentionPolicy = PathRetentionPolicy(chaindedup.RetentionSemanticDedup)
	PathRetentionHighestConfidence PathRetentionPolicy = PathRetentionPolicy(chaindedup.RetentionHighestConfidence)
	PathRetentionCoveredPathDedup  PathRetentionPolicy = PathRetentionPolicy(chaindedup.RetentionCoveredPathDedup)
	PathRetentionNodeEdgeDedup     PathRetentionPolicy = PathRetentionPolicy(chaindedup.RetentionNodeEdgeDedup)
)

// Valid reports whether the retention policy is supported.
func (p PathRetentionPolicy) Valid() bool {
	switch p {
	case PathRetentionSemanticDedup, PathRetentionHighestConfidence, PathRetentionCoveredPathDedup, PathRetentionNodeEdgeDedup:
		return true
	default:
		return false
	}
}

// retainPaths delegates semantic path retention to the shared codeindex policy.
func retainPaths(findings []*types.Finding, policy PathRetentionPolicy) []*types.Finding {
	if len(findings) < 2 {
		return findings
	}
	candidates := make([]chaindedup.Candidate, len(findings))
	for index, finding := range findings {
		if finding == nil {
			continue
		}
		candidates[index] = chaindedup.Candidate{
			Nodes:      types.SemanticPathNodeIdentities(finding.Path),
			Edges:      types.SemanticPathEdgeKinds(finding.Path),
			GroupKey:   retentionGroupKey(finding, policy),
			Confidence: finding.Confidence,
			State:      string(finding.ResolutionState),
			Priority:   severityRank(finding),
			PathLength: len(finding.Path),
			StableKey:  findingStableIdentity(finding),
			Relations:  findingCoverageRelations(finding),
		}
	}
	indexes, err := chaindedup.Retain(candidates, chaindedup.RetentionPolicy(policy))
	if err != nil {
		return findings
	}
	retained := make([]*types.Finding, 0, len(indexes))
	for _, index := range indexes {
		retained = append(retained, findings[index])
	}
	sortFindings(retained)
	return retained
}

// retentionGroupKey preserves policy-specific grouping outside the shared path identity.
func retentionGroupKey(finding *types.Finding, policy PathRetentionPolicy) string {
	if finding == nil {
		return ""
	}
	var context strings.Builder
	writeIdentityPart(&context, finding.RootID)
	writeIdentityPart(&context, string(finding.QueryShape))
	contextKey := context.String()
	switch policy {
	case PathRetentionSemanticDedup, PathRetentionCoveredPathDedup, PathRetentionNodeEdgeDedup:
		var builder strings.Builder
		for _, part := range []string{contextKey, finding.RuleID, string(finding.RuleType), string(finding.Locate), string(finding.ConfirmationKind)} {
			writeIdentityPart(&builder, part)
		}
		return builder.String()
	case PathRetentionHighestConfidence:
		if identity, ok := pathRetentionIdentity(finding); ok {
			return contextKey + identity
		}
		return contextKey + "unique:" + findingStableIdentity(finding)
	default:
		return contextKey
	}
}

// findingCoverageRelations retains semantic constraints and per-edge provenance.
func findingCoverageRelations(finding *types.Finding) []chaindedup.Relation {
	result := make([]chaindedup.Relation, len(finding.Path))
	for index, hop := range finding.Path {
		if hop.Edge != nil {
			result[index] = chaindedup.Relation{Identity: hop.Edge.CoverageIdentity(), Origin: hop.Edge.Origin, State: hop.Edge.ResolutionState}
		}
	}
	return result
}

// preferredFinding selects one representative without depending on input order.
func preferredFinding(candidate, current *types.Finding) bool {
	if candidate == nil {
		return false
	}
	if current == nil {
		return true
	}
	if candidateRank, currentRank := severityRank(candidate), severityRank(current); candidateRank != currentRank {
		return candidateRank < currentRank
	}
	if confidence := compareConfidence(candidate.Confidence, current.Confidence); confidence != 0 {
		return confidence > 0
	}
	if state := compareResolutionState(candidate.ResolutionState, current.ResolutionState); state != 0 {
		return state > 0
	}
	return findingStableIdentity(candidate) < findingStableIdentity(current)
}

func severityRank(finding *types.Finding) int {
	if finding == nil {
		return int(^uint(0) >> 1)
	}
	rank, ok := rule.SeverityRank(finding.Severity)
	if !ok {
		return int(^uint(0) >> 1)
	}
	return rank
}

func compareResolutionState(left, right basetypes.QueryResolutionState) int {
	rank := func(value basetypes.QueryResolutionState) int {
		switch string(value) {
		case "resolved":
			return 3
		case "potential":
			return 2
		case "unresolved":
			return 1
		default:
			return 0
		}
	}
	leftRank, rightRank := rank(left), rank(right)
	if leftRank > rightRank {
		return 1
	}
	if leftRank < rightRank {
		return -1
	}
	return 0
}

// pathRetentionIdentity returns the group identity for a graph path finding.
func pathRetentionIdentity(finding *types.Finding) (string, bool) {
	if finding == nil || len(finding.Path) == 0 || finding.Subject == nil || finding.Target == nil ||
		finding.Subject.ID == "" || finding.Target.ID == "" {
		return "", false
	}
	var builder strings.Builder
	for _, part := range []string{
		finding.RuleID,
		string(finding.RuleType),
		finding.Subject.ID,
		finding.Target.ID,
	} {
		writeIdentityPart(&builder, part)
	}
	return builder.String(), true
}

// compareConfidence compares finite confidence values in descending order.
func compareConfidence(left, right float64) int {
	left = normalizedConfidence(left)
	right = normalizedConfidence(right)
	if left > right {
		return 1
	}
	if left < right {
		return -1
	}
	return 0
}

// normalizedConfidence treats malformed findings as the weakest evidence.
func normalizedConfidence(value float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return -1
	}
	return value
}
