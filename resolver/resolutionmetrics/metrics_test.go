package resolutionmetrics

import (
	"testing"
	"time"

	"github.com/winezer0/codeindex/resolver/callablepolicy"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/dynamicdispatch"
)

// TestSummarize verifies resolution, candidate, dynamic, and policy accounting.
func TestSummarize(t *testing.T) {
	dynamic := &basetypes.Edge{Kind: basetypes.EdgeCalls, ResolutionState: basetypes.ResolutionAmbiguous,
		ResolutionEvidence: basetypes.EvidenceReceiverType | basetypes.EvidenceWorkspaceIndex,
		Meta: map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{
			{CandidateID: "a", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: "test candidate"}}},
			{CandidateID: "b", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: "test candidate"}}},
		}, basetypes.MetaCandidateSource: "crossrepo_workspace",
			basetypes.MetaCallablePolicyIndeterminateReasons: []string{callablepolicy.ReasonVisibilityContextUnknown},
			basetypes.MetaCallablePolicyIndeterminateCount:   1}}
	dynamicdispatch.StampFact(dynamic, basetypes.DynamicCallFact{Mechanism: basetypes.DynamicMechanismReflection, Key: "run", KeyKind: basetypes.DynamicKeyLiteral})
	rejected := &basetypes.Edge{Kind: basetypes.EdgeCalls, ResolutionState: basetypes.ResolutionUnresolved,
		ResolutionEvidence: basetypes.EvidenceExplicitImport, Meta: map[string]any{
			basetypes.MetaCallablePolicyRejectedReasons: []string{callablepolicy.ReasonConstructorConflict},
			basetypes.MetaCallablePolicyRejectedCount:   1}}
	truncated := &basetypes.Edge{Kind: basetypes.EdgeCalls, ResolutionState: basetypes.ResolutionMissing,
		Meta: map[string]any{basetypes.MetaCandidateStatus: basetypes.CandidateStatusTruncated}}
	dynamicdispatch.StampFact(truncated, basetypes.DynamicCallFact{Mechanism: basetypes.DynamicMechanismReflection, Key: "run", KeyKind: basetypes.DynamicKeyLiteral})

	got := Summarize([]*basetypes.Edge{nil, {Kind: basetypes.EdgeDefines}, dynamic, rejected, truncated}, time.Second)
	if got.Edges != 3 || got.Ambiguous != 1 || got.Unresolved != 1 || got.Missing != 1 || got.CandidateEdges != 1 || got.CandidateCount != 2 || got.MaxCandidates != 2 {
		t.Fatalf("outcome metrics = %#v", got)
	}
	if got.DynamicEdges != 2 || got.DynamicCandidateEdges != 1 || got.DynamicTruncatedEdges != 1 || got.CrossRepoCandidateEdges != 1 {
		t.Fatalf("dynamic metrics = %#v", got)
	}
	if got.CallablePolicyRejected != 1 || got.CallablePolicyIndeterminate != 1 || got.ImportEvidenceEdges != 1 || got.ReceiverEvidenceEdges != 1 || got.WorkspaceEvidenceEdges != 1 {
		t.Fatalf("evidence metrics = %#v", got)
	}
	if got.ResolutionDuration != time.Second || got.CandidateMetadataBytes == 0 || got.CallablePolicyReasons[callablepolicy.ReasonConstructorConflict] != 1 {
		t.Fatalf("detail metrics = %#v", got)
	}
}

// TestSummarizeCountsFilteredPolicyOutcomes verifies non-active filtering diagnostics.
func TestSummarizeCountsFilteredPolicyOutcomes(t *testing.T) {
	edge := &basetypes.Edge{Kind: basetypes.EdgeCalls, Meta: map[string]any{
		basetypes.MetaCallablePolicyRejectedReasons:      []string{callablepolicy.ReasonPrivateOwnerConflict},
		basetypes.MetaCallablePolicyIndeterminateReasons: []string{callablepolicy.ReasonVisibilityContextUnknown},
		basetypes.MetaCallablePolicyRejectedCount:        3,
		basetypes.MetaCallablePolicyIndeterminateCount:   2,
	}}
	got := Summarize([]*basetypes.Edge{edge}, 0)
	if got.CallablePolicyRejected != 1 || got.CallablePolicyIndeterminate != 1 || got.CallablePolicyRejectedCandidates != 3 || got.CallablePolicyIndeterminateCandidates != 2 || got.CallablePolicyReasons[callablepolicy.ReasonPrivateOwnerConflict] != 1 {
		t.Fatalf("Summarize() = %#v", got)
	}
}

// TestCandidateMetadataSizeHandlesInvalidValues verifies nil and marshal failures.
func TestCandidateMetadataSizeHandlesInvalidValues(t *testing.T) {
	if candidateMetadataSize(nil) != 0 {
		t.Fatal("nil edge metadata size must be zero")
	}
	edge := &basetypes.Edge{Meta: map[string]any{basetypes.MetaCandidateEvidence: func() {}}}
	if candidateMetadataSize(edge) != 0 {
		t.Fatal("invalid metadata size must be zero")
	}
}
