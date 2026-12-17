package flowhttp

import (
	"slices"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// flowQueryDiagnostics keeps search work and evidence coverage independent per query profile.
type flowQueryDiagnostics struct {
	Profile             basetypes.FlowProfile         `json:"profile"`
	Truncation          toolscontract.QueryTruncation `json:"truncation"`
	CoverageLimited     bool                          `json:"coverage_limited"`
	LowerBound          int                           `json:"lower_bound,omitempty"`
	Gaps                []string                      `json:"gaps,omitempty"`
	GapEvidence         []flowEvidenceGap             `json:"gap_evidence,omitempty"`
	FullValueFlowStatus string                        `json:"full_value_flow_status,omitempty"`
}

// queryDiagnostics projects one native query without inferring coverage loss from candidates.
func queryDiagnostics(profile basetypes.FlowProfile, part flowResult) flowQueryDiagnostics {
	d := flowQueryDiagnostics{Profile: profile, Truncation: part.Truncation, LowerBound: part.LowerBound,
		Gaps: part.Gaps, GapEvidence: part.GapEvidence, FullValueFlowStatus: part.FullValueFlowStatus}
	d.Truncation.Reasons = slices.Clone(d.Truncation.Reasons)
	d.GapEvidence = slices.Clone(d.GapEvidence)
	for i := range d.GapEvidence {
		gap := &d.GapEvidence[i]
		gap.Nature = analysiscontract.NormalizeDiagnosticNature(gap.Nature, gap.Code, gap.Truncated)
		d.recordNature(gap.Nature, gap.Code)
	}
	for _, code := range d.Gaps {
		if slices.ContainsFunc(d.GapEvidence, func(gap flowEvidenceGap) bool { return gap.Code == code }) || slices.Contains(d.Truncation.Reasons, code) {
			continue
		}
		d.recordNature(analysiscontract.NormalizeDiagnosticNature("", code, false), code)
	}
	return d
}

// recordNature leaves normal exclusions and complete negative results outside both limitations.
func (d *flowQueryDiagnostics) recordNature(nature analysiscontract.DiagnosticNature, code string) {
	if nature == analysiscontract.DiagnosticBudget {
		d.Truncation.Truncated = true
		d.Truncation.Reasons = appendUniqueStrings(d.Truncation.Reasons, code)
	} else if nature == analysiscontract.DiagnosticMissing && code != "" && code != analysiscontract.GapNoPath {
		d.CoverageLimited = true
	}
}

// mergeQueryDiagnostics preserves profile ownership across independently bounded subqueries.
func mergeQueryDiagnostics(groups []flowQueryDiagnostics, additions ...flowQueryDiagnostics) []flowQueryDiagnostics {
	for _, addition := range additions {
		index := slices.IndexFunc(groups, func(group flowQueryDiagnostics) bool { return group.Profile == addition.Profile })
		if index < 0 {
			groups = append(groups, addition)
			continue
		}
		group := &groups[index]
		group.Truncation = mergeTruncation(group.Truncation, addition.Truncation)
		group.CoverageLimited = group.CoverageLimited || addition.CoverageLimited
		group.LowerBound += addition.LowerBound
		group.Gaps = appendUniqueStrings(group.Gaps, addition.Gaps...)
		group.GapEvidence = append(group.GapEvidence, addition.GapEvidence...)
		if group.FullValueFlowStatus == "" {
			group.FullValueFlowStatus = addition.FullValueFlowStatus
		} else if addition.FullValueFlowStatus != "" && group.FullValueFlowStatus != addition.FullValueFlowStatus {
			group.FullValueFlowStatus = "unknown"
		}
	}
	return groups
}

// limitQueryDiagnostics records response path limits on the affected query only.
func limitQueryDiagnostics(groups []flowQueryDiagnostics, profile basetypes.FlowProfile) []flowQueryDiagnostics {
	return mergeQueryDiagnostics(groups, flowQueryDiagnostics{Profile: profile,
		Truncation: toolscontract.QueryTruncation{Truncated: true, Reasons: []string{graphquery.TruncationPathBudget}}})
}
