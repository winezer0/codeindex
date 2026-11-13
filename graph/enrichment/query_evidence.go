package enrichment

import (
	"slices"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// FlowRetryEligible keeps conflicts and unsupported mechanisms out of automatic expansion.
func FlowRetryEligible(profile basetypes.FlowProfile, evidence toolscontract.FlowEvidence) bool {
	return flowRetryEligible(profile, evidence, nil)
}

// PairFlowRetryEligible ignores only root diagnostics unassigned to every requested pair.
func PairFlowRetryEligible(profile basetypes.FlowProfile, result toolscontract.FlowPathResult) bool {
	return flowRetryEligible(profile, result.FlowEvidence, func(gap toolscontract.Gap) bool {
		return gap.Scope == analysiscontract.GapScopeRoot && gap.ID != "" && len(gap.PrefixNodeIDs) > 1 &&
			!gap.Truncated && len(result.Pairs) > 0 && !slices.ContainsFunc(result.Pairs, func(pair toolscontract.FlowPairResult) bool {
			return slices.Contains(pair.GapIDs, gap.ID)
		})
	})
}

func flowRetryEligible(profile basetypes.FlowProfile, evidence toolscontract.FlowEvidence, unrelated func(toolscontract.Gap) bool) bool {
	// Value-flow overlays cannot add missing Calls edges or external function bodies.
	if profile != basetypes.FlowTaint && profile != basetypes.FlowData {
		return false
	}
	for _, gap := range evidence.Gaps {
		if unrelated != nil && unrelated(gap) {
			continue
		}
		switch gap.Code {
		case graphquery.GapCallSiteConflict, graphquery.GapSlotConflict, graphquery.GapScopeConflict,
			graphquery.GapInvalidRouteBinding, graphquery.GapAsyncContextUnsupported, graphquery.GapCallbackContextUnsupported:
			return false
		}
	}
	return !slices.ContainsFunc(evidence.Paths, func(path toolscontract.GraphPath) bool {
		return path.Classification != toolscontract.FlowPathExecutionOnly
	})
}

// RetainFlowDiscovery preserves positive paths and marks bounded absence incomplete.
func RetainFlowDiscovery(evidence *toolscontract.FlowEvidence, loss toolscontract.QueryTruncation) {
	if evidence == nil || !loss.Truncated {
		return
	}
	evidence.Truncated = true
	evidence.TruncationReasons = NormalizeGapCodes(append(evidence.TruncationReasons, loss.Reasons...))
	if !slices.ContainsFunc(evidence.Gaps, func(gap toolscontract.Gap) bool { return gap.ID == graphquery.GapCandidateDiscoveryIncomplete }) {
		evidence.Gaps = append(evidence.Gaps, toolscontract.Gap{ID: graphquery.GapCandidateDiscoveryIncomplete, Code: graphquery.GapCandidateDiscoveryIncomplete, Truncated: true})
	}
}

// RetainPairFlowDiscovery attaches discovery limits to complete negative pairs only.
func RetainPairFlowDiscovery(result *toolscontract.FlowPathResult, loss toolscontract.QueryTruncation) {
	if result == nil || !loss.Truncated {
		return
	}
	RetainFlowDiscovery(&result.FlowEvidence, loss)
	for i := range result.Pairs {
		pair := &result.Pairs[i]
		if pair.State == toolscontract.FlowPairNoPath {
			pair.State = toolscontract.FlowPairIncomplete
			pair.GapIDs = NormalizeGapCodes(append(pair.GapIDs, graphquery.GapCandidateDiscoveryIncomplete))
		}
	}
}

// RetainNeighborhoodFlowDiscovery attaches discovery limits to complete negative roots only.
func RetainNeighborhoodFlowDiscovery(result *toolscontract.FlowNeighborhoodResult, loss toolscontract.QueryTruncation) {
	if result == nil || !loss.Truncated {
		return
	}
	RetainFlowDiscovery(&result.FlowEvidence, loss)
	for i := range result.Roots {
		root := &result.Roots[i]
		if root.State == toolscontract.FlowRootNoPath {
			root.State = toolscontract.FlowRootIncomplete
			root.GapIDs = NormalizeGapCodes(append(root.GapIDs, graphquery.GapCandidateDiscoveryIncomplete))
		}
	}
}
