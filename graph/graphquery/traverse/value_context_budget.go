package traverse

import (
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

// exceedsValueContextBudget rejects only edges that would push another invocation frame.
func exceedsValueContextBudget(state pathState, edge *basetypes.Edge, reverse bool, policy Policy) bool {
	limit := policy.Budget.MaxContextDepth
	if limit <= 0 {
		limit = querypolicy.DefaultMaxContextDepth
	}
	if edge == nil || len(state.callFrames) < limit {
		return false
	}
	fact := basetypes.DataflowFactFromEdge(edge)
	if reverse {
		if edge.Kind != basetypes.EdgeReturnsTo {
			return false
		}
		_, pushes := reverseCallFrameFromReturn(edge, fact)
		return pushes
	}
	if edge.Kind != basetypes.EdgeCalls && edge.Kind != basetypes.EdgeArgOf && !localCaptureInvocation(edge) {
		return false
	}
	_, pushes := callFrameFromEdge(state.node, edge, fact, policy)
	return pushes
}
