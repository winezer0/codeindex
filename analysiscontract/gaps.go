package analysiscontract

import "github.com/winezer0/parser/basetypes"

// GapAccessValueFlowUnproven means an access edge does not establish a value
// transfer. It makes no claim about the underlying memory or alias binding.
const GapAccessValueFlowUnproven = basetypes.GapAccessValueFlowUnproven

// DiagnosticNature describes the effect of a diagnostic on query completeness.
type DiagnosticNature string

const (
	DiagnosticFiltered           DiagnosticNature = "normal_filter"
	DiagnosticMissing            DiagnosticNature = "evidence_missing"
	DiagnosticBudget             DiagnosticNature = "budget_truncated"
	GapNoPath                                     = "no_path"
	GapEntrypointUnknown                          = "entrypoint_unknown"
	GapEntrypointCycleBoundary                    = "entrypoint_cycle_boundary"
	GapCandidateIdentityUnproven                  = "candidate_identity_unproven"
)

// NormalizeDiagnosticNature keeps unknown classifications conservative and budgets authoritative.
func NormalizeDiagnosticNature(nature DiagnosticNature, code string, truncated bool) DiagnosticNature {
	if truncated || code == basetypes.GapValueContextBudget || code == basetypes.GapValueBindingBudget {
		return DiagnosticBudget
	}
	if nature == DiagnosticFiltered || nature == DiagnosticBudget {
		return nature
	}
	return DiagnosticMissing
}

// GapAffectsCompleteness is the shared rule for query limitations and normal exclusions.
func GapAffectsCompleteness(nature DiagnosticNature, code string, truncated bool) bool {
	resolved := NormalizeDiagnosticNature(nature, code, truncated)
	return resolved == DiagnosticBudget || code != GapNoPath && resolved != DiagnosticFiltered
}

type GapScope string

const (
	GapScopeQuery GapScope = "query"
	GapScopeRoot  GapScope = "root"
	GapScopePair  GapScope = "pair"
)

// GapScopeForEndpoints describes only the endpoints actually recorded.
func GapScopeForEndpoints(from, to string) GapScope {
	if from != "" && to != "" {
		return GapScopePair
	}
	if from != "" {
		return GapScopeRoot
	}
	return GapScopeQuery
}
