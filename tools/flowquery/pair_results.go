package flowquery

import (
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graphquery"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type pairGapContext struct {
	sources    []string
	targets    []string
	paths      []toolscontract.GraphPath
	boundaries []toolscontract.PotentialPath
}

func pairResults(sources, targets []string, existing map[string]bool, result toolscontract.FlowPathResult) []toolscontract.FlowPairResult {
	pairs := make([]toolscontract.FlowPairResult, 0, len(sources)*len(targets))
	gapContext := pairGapContext{sources: sources, targets: targets, paths: result.Paths, boundaries: result.PotentialPaths}
	for _, source := range sources {
		for _, target := range targets {
			pair := toolscontract.FlowPairResult{SourceID: source, TargetID: target}
			for _, path := range result.Paths {
				if len(path.NodeIDs) > 0 && path.NodeIDs[0] == source && path.NodeIDs[len(path.NodeIDs)-1] == target {
					pair.PathIDs = append(pair.PathIDs, path.ID)
				}
			}
			for _, gap := range result.Gaps {
				if gapAppliesToPair(gap, source, target, gapContext) {
					pair.GapIDs = append(pair.GapIDs, gap.ID)
				}
			}
			for _, boundary := range result.PotentialPaths {
				if boundaryAppliesToPair(boundary, source, target) {
					pair.BoundaryIDs = append(pair.BoundaryIDs, boundary.ID)
				}
			}
			switch {
			case !existing[source]:
				pair.State = toolscontract.FlowPairSourceMissing
			case !existing[target]:
				pair.State = toolscontract.FlowPairTargetMissing
			case len(pair.PathIDs) > 0:
				pair.State = toolscontract.FlowPairFound
			case result.Truncated && result.TruncationReason == graphquery.TruncationPathBudget:
				pair.State = toolscontract.FlowPairNotEvaluated
			case pairHasIncompleteEvidence(pair, result, gapContext):
				pair.State = toolscontract.FlowPairIncomplete
			default:
				pair.State = toolscontract.FlowPairNoPath
			}
			pairs = append(pairs, pair)
		}
	}
	return pairs
}

func gapAppliesToPair(gap toolscontract.Gap, source, target string, context pairGapContext) bool {
	if analysiscontract.NormalizeDiagnosticNature(gap.Nature, gap.Code, gap.Truncated) == analysiscontract.DiagnosticFiltered {
		return false
	}
	if len(gap.PrefixNodeIDs) > 0 && gap.PrefixNodeIDs[0] != source {
		return false
	}
	if gap.TargetNodeID != "" && gap.TargetNodeID != target {
		return false
	}
	if gapMatchesBoundaryPrefix(gap, source, context.boundaries) {
		if len(gap.CandidateNodeIDs) > 0 {
			return containsID(gap.CandidateNodeIDs, target)
		}
		if len(gap.CandidateEvidence) > 0 {
			return hasCandidateEvidence(gap.CandidateEvidence, target)
		}
		if gap.TargetNodeID != "" {
			return gap.TargetNodeID == target
		}
		if containsID(context.targets, gap.To) {
			return gap.To == target
		}
		return false
	}
	if containsID(context.sources, gap.From) && gap.From != source {
		return false
	}
	if containsID(context.targets, gap.To) && gap.To != target {
		return false
	}
	switch gap.Scope {
	case analysiscontract.GapScopePair:
		return gap.From != "" && gap.To != "" && gap.From == source && gap.To == target
	case analysiscontract.GapScopeRoot:
		if pairHasPath(context.paths, source, target) || gap.From == "" || gap.From != source {
			return false
		}
		// A reached operation loss prevents proving absence for this root.
		// It does not claim that the missing operation reaches a particular target.
		if gap.Diagnostic != nil {
			return true
		}
		if len(gap.PrefixNodeIDs) > 1 {
			if gap.TargetNodeID != "" {
				return gap.TargetNodeID == target
			}
			if len(gap.CandidateNodeIDs) > 0 {
				return containsID(gap.CandidateNodeIDs, target)
			}
			if len(gap.CandidateEvidence) > 0 {
				return hasCandidateEvidence(gap.CandidateEvidence, target)
			}
			return branchGapMatchesCandidateBoundary(gap.PrefixNodeIDs, source, target, context.boundaries)
		}
		return true
	case analysiscontract.GapScopeQuery:
		return !pairHasPath(context.paths, source, target) && len(context.sources) == 1 && len(context.targets) == 1 && context.sources[0] == source && context.targets[0] == target
	default:
		return gap.From != "" && gap.To != "" && gap.From == source && gap.To == target
	}
}

func branchGapMatchesCandidateBoundary(prefix []string, source, target string, boundaries []toolscontract.PotentialPath) bool {
	for _, boundary := range boundaries {
		if len(boundary.PrefixNodes) < 2 || boundary.PrefixNodes[0] != source || !prefixesShareBranch(prefix, boundary.PrefixNodes) {
			continue
		}
		if hasCandidateEvidence(boundary.CandidateEvidence, target) {
			return true
		}
	}
	return false
}

func prefixesShareBranch(left, right []string) bool {
	if len(left) < 2 || len(right) < 2 {
		return false
	}
	limit := len(left)
	if len(right) < limit {
		limit = len(right)
	}
	for index := 0; index < limit; index++ {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func pairHasPath(paths []toolscontract.GraphPath, source, target string) bool {
	for _, path := range paths {
		if len(path.NodeIDs) > 0 && path.NodeIDs[0] == source && path.NodeIDs[len(path.NodeIDs)-1] == target {
			return true
		}
	}
	return false
}

func gapMatchesBoundaryPrefix(gap toolscontract.Gap, source string, boundaries []toolscontract.PotentialPath) bool {
	for _, boundary := range boundaries {
		prefixSource := ""
		if len(boundary.PrefixNodes) > 0 {
			prefixSource = boundary.PrefixNodes[0]
		}
		if prefixSource != source || boundary.BoundaryRef.From != gap.From || boundary.BoundaryRef.To != gap.To {
			continue
		}
		if gap.Kind != "" && gap.Kind != boundary.BoundaryRef.Kind {
			continue
		}
		return true
	}
	return false
}

func boundaryAppliesToPair(boundary toolscontract.PotentialPath, source, target string) bool {
	if len(boundary.PrefixNodes) > 0 && boundary.PrefixNodes[0] != source {
		return false
	}
	return len(boundary.CandidateEvidence) == 0 || hasCandidateEvidence(boundary.CandidateEvidence, target)
}

func hasCandidateEvidence(candidates []basetypes.CandidateEvidence, target string) bool {
	for _, candidate := range candidates {
		if candidate.CandidateID == target {
			return true
		}
	}
	return false
}

func pairHasIncompleteEvidence(pair toolscontract.FlowPairResult, result toolscontract.FlowPathResult, context pairGapContext) bool {
	for _, gap := range result.Gaps {
		if !containsID(pair.GapIDs, gap.ID) {
			continue
		}
		if analysiscontract.GapAffectsCompleteness(gap.Nature, gap.Code, gap.Truncated) {
			return true
		}
	}
	if len(pair.BoundaryIDs) > 0 {
		return true
	}
	if !result.Truncated {
		return false
	}
	if result.TruncationReason == graphquery.TruncationPathBudget {
		return true
	}
	for _, gap := range result.Gaps {
		if gap.Truncated && gapAppliesToPair(gap, pair.SourceID, pair.TargetID, context) {
			return true
		}
	}
	if hasUnscopedTruncation(result.Gaps, context) {
		return true
	}
	return !hasScopedTruncation(result.Gaps, context)
}

func hasScopedTruncation(gaps []toolscontract.Gap, context pairGapContext) bool {
	for _, gap := range gaps {
		if !gap.Truncated || gap.Code == graphquery.TruncationPathBudget {
			continue
		}
		if len(gap.PrefixNodeIDs) > 0 || gap.TargetNodeID != "" || containsID(context.sources, gap.From) || containsID(context.targets, gap.To) || gapHasBoundaryPrefix(gap, context.boundaries) {
			return true
		}
	}
	return false
}

func hasUnscopedTruncation(gaps []toolscontract.Gap, context pairGapContext) bool {
	for _, gap := range gaps {
		if !gap.Truncated || gap.Code == graphquery.TruncationPathBudget {
			continue
		}
		if len(gap.PrefixNodeIDs) == 0 && gap.TargetNodeID == "" && !containsID(context.sources, gap.From) && !containsID(context.targets, gap.To) && !gapHasBoundaryPrefix(gap, context.boundaries) {
			return true
		}
	}
	return false
}

func gapHasBoundaryPrefix(gap toolscontract.Gap, boundaries []toolscontract.PotentialPath) bool {
	for _, boundary := range boundaries {
		if boundary.BoundaryRef.From != gap.From || boundary.BoundaryRef.To != gap.To {
			continue
		}
		if gap.Kind != "" && gap.Kind != boundary.BoundaryRef.Kind {
			continue
		}
		if len(boundary.PrefixNodes) > 0 {
			return true
		}
	}
	return false
}

func containsID(values []string, value string) bool {
	if value == "" {
		return false
	}
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}
