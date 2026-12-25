package engine

import (
	"context"
	"math"
	"slices"
	"strings"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
	types "github.com/winezer0/codeindex/ruleengine/finding"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// deduplicatePaths projects native findings once and applies the ordered shared query plan.
func deduplicatePaths(ctx context.Context, findings []*types.Finding, options chaindedup.Options, facts toolscontract.ChainFactsService) ([]*types.Finding, error) {
	steps, err := options.ResolveSteps()
	if err != nil {
		return findings, err
	}
	needsFunctions := slices.Contains(steps, chaindedup.StepFunctionFlow) || slices.Contains(steps, chaindedup.StepNearbyLine)
	covered := slices.Contains(steps, chaindedup.StepCovered)
	inputs := make([]chaindedup.QueryCandidate, len(findings))
	for index, f := range findings {
		if f == nil {
			continue
		}
		group := queryGroupKey(f)
		path := findingGraphPath(f)
		c := chaindedup.Candidate{Nodes: types.SemanticPathNodeIdentities(f.Path), Edges: types.SemanticPathEdgeKinds(f.Path), GroupKey: group,
			Chain: findingChain(f), Confidence: f.Confidence, State: string(f.ResolutionState), Priority: severityRank(f), PathLength: len(f.Path), StableKey: findingStableIdentity(f), Relations: findingCoverageRelations(f)}
		if (needsFunctions || covered && path.HasAsyncInvocation()) && facts != nil && len(path.Edges) > 0 && !path.Truncated {
			resolved, err := facts.QueryChainFacts(ctx, toolscontract.ChainFactsRequest{Path: path, IncludeCoverage: covered})
			if err != nil {
				return findings, err
			}
			c.Chain = resolved.Chain
			if len(resolved.CoverageRelations) == len(path.Edges) {
				c.Relations = resolved.CoverageRelations
			}
		}
		var entry chaindedup.EntryCandidate
		if len(f.Path) > 0 && f.Path[0].From != nil {
			entry = toolscontract.EntryFromPath(path, *f.Path[0].From, group, c.StableKey)
		}
		inputs[index] = chaindedup.QueryCandidate{Candidate: c, Entry: entry, Incomplete: path.Truncated}
	}
	groups, err := chaindedup.DeduplicateChains(inputs, options)
	if err != nil {
		return findings, err
	}
	retained := make([]*types.Finding, 0, len(groups))
	for _, g := range groups {
		retained = append(retained, findings[g.Primary])
	}
	sortFindings(retained)
	return retained, nil
}

// queryGroupKey preserves rule and query contracts without grouping by display names.
func queryGroupKey(f *types.Finding) string {
	var b strings.Builder
	for _, part := range []string{f.RootID, string(f.QueryShape), f.RuleID, string(f.RuleType), string(f.Locate), string(f.ConfirmationKind)} {
		writeIdentityPart(&b, part)
	}
	return b.String()
}

// findingCoverageRelations retains semantic constraints and per-edge provenance.
func findingCoverageRelations(finding *types.Finding) []chaindedup.Relation {
	result := make([]chaindedup.Relation, len(finding.Path))
	for index, hop := range finding.Path {
		if hop.Edge != nil {
			edge := hop.Edge
			result[index] = chaindedup.Relation{Identity: edge.OccurrenceCoverageIdentity(), Origin: edge.Origin, State: edge.ResolutionState}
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

// findingGraphPath preserves ordered call occurrences and rejects malformed alignment.
func findingGraphPath(finding *types.Finding) toolscontract.GraphPath {
	path := toolscontract.GraphPath{Confidence: finding.Confidence, State: string(finding.ResolutionState), Truncated: len(finding.GraphGaps) > 0}
	for index, hop := range finding.Path {
		if hop.From == nil || hop.To == nil || hop.Edge == nil {
			return toolscontract.GraphPath{Truncated: true}
		}
		if index == 0 {
			path.NodeIDs = append(path.NodeIDs, hop.From.ID)
		} else if hop.From.ID != path.NodeIDs[index] {
			return toolscontract.GraphPath{Truncated: true}
		}
		path.NodeIDs = append(path.NodeIDs, hop.To.ID)
		path.Edges = append(path.Edges, *hop.Edge)
	}
	return path
}

// findingChain projects full occurrences; missing positions remain unknown and independent.
func findingChain(finding *types.Finding) chainfuncsflow.Chain {
	if len(finding.Path) == 0 || len(finding.GraphGaps) > 0 {
		return chainfuncsflow.Chain{}
	}
	chain, err := toolscontract.ChainFromPath(findingGraphPath(finding))
	if err != nil {
		return chainfuncsflow.Chain{}
	}
	return chain
}
