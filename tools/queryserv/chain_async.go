package queryserv

import (
	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// chainArgumentTransition classifies a proven invocation binding using the actual parameter owner.
func chainArgumentTransition(edge toolscontract.EdgeInfo, target *basetypes.Node) chainfuncsflow.Transition {
	// Classifying the binding does not rewrite its original evidence kind.
	edge.Kind = basetypes.EdgeCalls
	if target == nil {
		return edge.InvocationTransition()
	}
	return edge.InvocationTransitionForCallable(target.Meta)
}

// chainResultTransition preserves the wait boundary and refuses deferred-body return proof.
func chainResultTransition(edge toolscontract.EdgeInfo, source *basetypes.Node) chainfuncsflow.Transition {
	switch chainArgumentTransition(edge, source) {
	case chainfuncsflow.TransitionCall, chainfuncsflow.TransitionAsyncCall:
		return chainfuncsflow.TransitionReturn
	case chainfuncsflow.TransitionAwait:
		return chainfuncsflow.TransitionAwaitReturn
	default:
		return ""
	}
}
