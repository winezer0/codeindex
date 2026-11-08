package enrichment

import (
	"testing"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func TestNativeFlowRetryEvidencePolicy(t *testing.T) {
	for _, profile := range []basetypes.FlowProfile{basetypes.FlowTaint, basetypes.FlowData} {
		if !FlowRetryEligible(profile, toolscontract.FlowEvidence{}) {
			t.Fatalf("empty %s query should permit bounded expansion", profile)
		}
		for _, code := range []string{graphquery.GapCallSiteConflict, graphquery.GapSlotConflict, graphquery.GapScopeConflict, graphquery.GapInvalidRouteBinding, graphquery.GapAsyncContextUnsupported, graphquery.GapCallbackContextUnsupported} {
			if FlowRetryEligible(profile, toolscontract.FlowEvidence{Gaps: []toolscontract.Gap{{Code: code}}}) {
				t.Fatalf("%s conflict %s was eligible", profile, code)
			}
		}
		for _, classification := range []string{toolscontract.FlowPathVerified, toolscontract.FlowPathCandidate} {
			if FlowRetryEligible(profile, toolscontract.FlowEvidence{Paths: []toolscontract.GraphPath{{Classification: classification}}}) {
				t.Fatalf("existing %s path should not expand", classification)
			}
		}
		if !FlowRetryEligible(profile, toolscontract.FlowEvidence{Paths: []toolscontract.GraphPath{{Classification: toolscontract.FlowPathExecutionOnly}}}) {
			t.Fatalf("execution-only %s result should permit expansion", profile)
		}
	}
	if !FlowRetryEligible(basetypes.FlowCall, toolscontract.FlowEvidence{}) || FlowRetryEligible(basetypes.FlowGraph, toolscontract.FlowEvidence{}) {
		t.Fatal("call/graph retry policy changed")
	}
}

func TestNativePairFlowRetryIgnoresOnlyUnassignedRootBranch(t *testing.T) {
	result := toolscontract.FlowPathResult{
		FlowEvidence: toolscontract.FlowEvidence{Gaps: []toolscontract.Gap{{ID: "side", Code: graphquery.GapSlotConflict, Scope: analysiscontract.GapScopeRoot, PrefixNodeIDs: []string{"source", "side"}}}},
		Pairs:        []toolscontract.FlowPairResult{{SourceID: "source", TargetID: "sink", State: toolscontract.FlowPairNoPath}},
	}
	if !PairFlowRetryEligible(basetypes.FlowTaint, result) {
		t.Fatal("unassigned side branch suppressed the requested pair")
	}
	result.Pairs[0].GapIDs = []string{"side"}
	if PairFlowRetryEligible(basetypes.FlowTaint, result) {
		t.Fatal("assigned pair conflict was ignored")
	}
}

func TestNativeDiscoveryRetentionPreservesPositiveAndMissingOutcomes(t *testing.T) {
	loss := toolscontract.QueryTruncation{Truncated: true, Reasons: []string{graphquery.TruncationMaxCandidates}}
	result := toolscontract.FlowPathResult{
		FlowEvidence: toolscontract.FlowEvidence{Paths: []toolscontract.GraphPath{{ID: "proof", Classification: toolscontract.FlowPathVerified}}},
		Pairs:        []toolscontract.FlowPairResult{{State: toolscontract.FlowPairFound}, {State: toolscontract.FlowPairNoPath}, {State: toolscontract.FlowPairSourceMissing}},
	}
	RetainPairFlowDiscovery(&result, loss)
	RetainPairFlowDiscovery(&result, loss)
	if !result.Truncated || len(result.Gaps) != 1 || len(result.Paths) != 1 || result.Pairs[0].State != toolscontract.FlowPairFound ||
		result.Pairs[1].State != toolscontract.FlowPairIncomplete || result.Pairs[2].State != toolscontract.FlowPairSourceMissing {
		t.Fatalf("retained pairs=%#v", result)
	}
	neighborhood := toolscontract.FlowNeighborhoodResult{Roots: []toolscontract.FlowRootResult{{State: toolscontract.FlowRootFound}, {State: toolscontract.FlowRootNoPath}, {State: toolscontract.FlowRootMissing}}}
	RetainNeighborhoodFlowDiscovery(&neighborhood, loss)
	if !neighborhood.Truncated || neighborhood.Roots[0].State != toolscontract.FlowRootFound || neighborhood.Roots[1].State != toolscontract.FlowRootIncomplete || neighborhood.Roots[2].State != toolscontract.FlowRootMissing {
		t.Fatalf("retained roots=%#v", neighborhood)
	}
}
