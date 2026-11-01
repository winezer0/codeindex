package analysiscontract

import "github.com/winezer0/parser/basetypes"

// GapAccessValueFlowUnproven means an access edge does not establish a value
// transfer. It makes no claim about the underlying memory or alias binding.
const GapAccessValueFlowUnproven = basetypes.GapAccessValueFlowUnproven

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
