package analysiscontract

// GapAccessValueFlowUnproven means an access edge does not establish a value
// transfer. It makes no claim about the underlying memory or alias binding.
const GapAccessValueFlowUnproven = "access_value_flow_unproven"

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
