package flowhttp

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// diagnosticsFor retrieves a profile in assertions without borrowing another query's limitations.
func (r SearchResponse) diagnosticsFor(profile basetypes.FlowProfile) flowQueryDiagnostics {
	for _, group := range r.Diagnostics {
		if group.Profile == profile {
			return group
		}
	}
	return flowQueryDiagnostics{Profile: profile}
}

// TestDiagnosticNatureCompleteness keeps normal exclusions visible without hiding missing branches.
func TestDiagnosticNatureCompleteness(t *testing.T) {
	filtered := flowEvidenceGap{Code: analysiscontract.GapAccessValueFlowUnproven, Nature: analysiscontract.DiagnosticFiltered}
	for _, tt := range []struct {
		name      string
		gaps      []flowEvidenceGap
		truncated bool
		codes     []string
		want      bool
	}{
		{"normal", []flowEvidenceGap{filtered}, false, []string{}, false},
		{"unknown", []flowEvidenceGap{{Code: filtered.Code}}, false, []string{filtered.Code}, true},
		{"missing definition", []flowEvidenceGap{{Code: basetypes.GapValueDefinitionMissing, Nature: analysiscontract.DiagnosticMissing}}, false, []string{basetypes.GapValueDefinitionMissing}, true},
		{"opaque call", []flowEvidenceGap{{Code: basetypes.GapOpaqueValueFlow, Nature: analysiscontract.DiagnosticMissing}}, false, []string{basetypes.GapOpaqueValueFlow}, true},
		{"mixed", []flowEvidenceGap{filtered, {Code: basetypes.GapValueDefinitionMissing}}, false, []string{basetypes.GapValueDefinitionMissing}, true},
		{"same code mixed", []flowEvidenceGap{filtered, {Code: filtered.Code}}, false, []string{filtered.Code}, true},
		{"budget", []flowEvidenceGap{{Code: basetypes.GapValueContextBudget, Nature: analysiscontract.DiagnosticFiltered}}, false, []string{basetypes.GapValueContextBudget}, true},
		{"global limit", []flowEvidenceGap{filtered}, true, []string{}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			codes := evidenceGapCodes(tt.gaps)
			require.Equal(t, tt.codes, codes)
			d := queryDiagnostics(basetypes.FlowTaint, flowResult{Truncation: toolscontract.QueryTruncation{Truncated: tt.truncated}, Gaps: codes, GapEvidence: tt.gaps})
			budget := tt.truncated || tt.name == "budget"
			require.Equal(t, budget, d.Truncation.Truncated)
			require.Equal(t, tt.want && !budget, d.CoverageLimited)
		})
	}
}

// TestQueryDiagnosticOwnership separates simultaneous limits without losing shared evidence identities.
func TestQueryDiagnosticOwnership(t *testing.T) {
	gap := flowEvidenceGap{ID: "shared", Code: analysiscontract.GapAccessValueFlowUnproven, Nature: analysiscontract.DiagnosticMissing}
	collector := newFlowResultCollector(nil, nil, 2)
	collector.addFlow(flowResult{Truncation: toolscontract.QueryTruncation{Truncated: true, Reasons: []string{"max_depth"}}, GapEvidence: []flowEvidenceGap{gap}}, flowPathMeta{})
	filtered := gap
	filtered.Nature = analysiscontract.DiagnosticFiltered
	collector.addData(flowResult{GapEvidence: []flowEvidenceGap{filtered}}, flowPathMeta{})
	collector.addData(flowResult{Gaps: []string{basetypes.GapValueBindingBudget}}, flowPathMeta{})
	result := collector.response()
	require.True(t, result.Truncation.Truncated)
	require.ElementsMatch(t, []string{"max_depth", basetypes.GapValueBindingBudget}, result.Truncation.Reasons)
	call, data := result.diagnosticsFor(basetypes.FlowCall), result.diagnosticsFor(basetypes.FlowTaint)
	require.True(t, call.Truncation.Truncated)
	require.True(t, call.CoverageLimited)
	require.Equal(t, []string{"max_depth"}, call.Truncation.Reasons)
	require.True(t, data.Truncation.Truncated)
	require.False(t, data.CoverageLimited)
	require.Equal(t, []string{basetypes.GapValueBindingBudget}, data.Truncation.Reasons)
	require.Equal(t, gap.ID, data.GapEvidence[0].ID)
	require.Equal(t, analysiscontract.DiagnosticFiltered, data.GapEvidence[0].Nature)
	encoded, err := json.Marshal(result)
	require.NoError(t, err)
	var wire map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(encoded, &wire))
	require.Contains(t, wire, "diagnostics")
	for _, retired := range []string{"data_incomplete", "gaps", "gap_evidence", "upgrade_statuses"} {
		require.NotContains(t, wire, retired)
	}
}

// TestQueryDiagnosticCandidateAndNegativeResults are complete unless actual evidence is missing.
func TestQueryDiagnosticCandidateAndNegativeResults(t *testing.T) {
	d := queryDiagnostics(basetypes.FlowTaint, flowResult{Paths: []flowPath{{Classification: basetypes.ValueProofCandidate}}, Gaps: []string{analysiscontract.GapNoPath}})
	require.False(t, d.Truncation.Truncated)
	require.False(t, d.CoverageLimited)
	native := flowResult{Truncation: toolscontract.QueryTruncation{Reasons: []string{"max_depth"}}, GapEvidence: []flowEvidenceGap{{Code: basetypes.GapValueBindingBudget}}}
	original := append([]string(nil), native.Truncation.Reasons...)
	d = queryDiagnostics(basetypes.FlowTaint, native)
	require.Equal(t, original, native.Truncation.Reasons)
	require.True(t, d.Truncation.Truncated)
	require.False(t, d.CoverageLimited)
}
