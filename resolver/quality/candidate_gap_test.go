package quality

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestAnalyzeCandidateGaps verifies gap classification and P2 cost estimates.
func TestAnalyzeCandidateGaps(t *testing.T) {
	unresolved := func() *basetypes.Edge {
		return &basetypes.Edge{Kind: basetypes.EdgeCalls, To: "UNRS::function::missing"}
	}
	withCandidate := unresolved()
	withCandidate.Meta = map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: "candidate", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: basetypes.ResolverReasonAmbiguousFallback}}}}}
	resolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "resolved", FilePath: "main.go", StartLine: 1, IsResolved: true}.ToNodeID()
	report := AnalyzeCandidateGaps([]CandidateGapObservation{
		{Language: basetypes.LanguageGo, Edge: unresolved(), MissingThirdPartyBinding: true, CriticalPathKnown: true, OnCriticalPath: true, ControlledCatalogMatches: 2, ControlledExpectationKnown: true, ExpectedControlledMatches: 1},
		{Language: basetypes.LanguagePython, Edge: unresolved(), ControlledCatalogMatches: basetypes.DefaultPersistedCandidateLimit + 1},
		{Language: basetypes.LanguageGo, Edge: withCandidate},
		{Language: basetypes.LanguageGo, Edge: &basetypes.Edge{Kind: basetypes.EdgeCalls, To: resolved}},
		{Language: basetypes.LanguageGo, Edge: &basetypes.Edge{Kind: basetypes.EdgeReads, To: "UNRS::value"}},
	})
	require.Equal(t, 4, report.TotalCalls)
	require.Equal(t, 2, report.NoCandidateCalls)
	require.Equal(t, map[string]int{basetypes.LanguageGo: 1, basetypes.LanguagePython: 1}, report.NoCandidateByLanguage)
	require.Equal(t, 1, report.ThirdPartyBindingMissing)
	require.Equal(t, 1, report.CriticalPathNoCandidate)
	require.Equal(t, 1, report.CriticalPathThirdPartyMissing)
	require.Equal(t, 1, report.CriticalPathLabeledCalls)
	require.Equal(t, 1, report.ControlledRecallableCalls)
	require.Equal(t, 13, report.ControlledCandidateBranches)
	require.Equal(t, 1, report.ControlledExpectedBranches)
	require.Equal(t, 2, report.ControlledLabeledBranches)
	require.Equal(t, 1, report.ControlledFalsePositiveBranches)
	require.Equal(t, 1, report.ControlledCandidateOverflowCalls)
	require.Equal(t, 0.5, report.ThirdPartyMissingRate())
	require.Equal(t, 0.5, report.ControlledOverflowRate())
	require.Equal(t, 0.5, report.ControlledFalsePositiveRate())
}

// TestValidateCandidateGaps verifies deterministic threshold failures.
func TestValidateCandidateGaps(t *testing.T) {
	gaps := CandidateGapReport{NoCandidateCalls: 2, ControlledCandidateBranches: 4, ControlledFalsePositiveBranches: 1}
	thresholds := CandidateGapThresholds{MaxIncorrectResolved: 0, MaxControlledOverflowRate: 0, MaxControlledFalsePositiveRate: 0.25}
	require.NoError(t, ValidateCandidateGaps(CandidateRecallReport{}, gaps, thresholds))
	require.Error(t, ValidateCandidateGaps(CandidateRecallReport{IncorrectResolved: 1}, gaps, thresholds))
	gaps.ControlledCandidateOverflowCalls = 1
	require.Error(t, ValidateCandidateGaps(CandidateRecallReport{}, gaps, thresholds))
	require.Error(t, ValidateCandidateGaps(CandidateRecallReport{}, CandidateGapReport{}, CandidateGapThresholds{MaxControlledOverflowRate: 2}))
}
