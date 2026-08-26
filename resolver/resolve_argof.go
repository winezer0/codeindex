package resolver

import (
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
)

// resolveArgOfByCallsite aligns argument ownership edges to the resolved calls target at the same callsite.
func (r *Resolver) resolveArgOfByCallsite(ctx *ResolverContext, e *basetypes.Edge, targetName string) bool {
	if r == nil || ctx == nil || e == nil || targetName == "" {
		return false
	}
	for _, call := range ctx.callsiteCalls(e) {
		if !resolvedCallTargetMatches(call, targetName) {
			continue
		}
		if e.To == call.To {
			return promoteEdgeResolutionFromCall(e, call)
		}
		if !queueResolverRetarget(ctx, e, call.To) {
			return false
		}
		copyEdgeResolution(e, call)
		e.Origin = call.Origin
		return true
	}
	return false
}

// sameCallsite checks whether two edges originate from the same source callsite.
func sameCallsite(left, right *basetypes.Edge) bool {
	if left == nil || right == nil {
		return false
	}
	return canonicalGraphPath(left.SourceFile) == canonicalGraphPath(right.SourceFile) && left.Line == right.Line
}

// resolvedCallTargetMatches checks whether the call target is resolved and matches the specified symbol name.
func resolvedCallTargetMatches(call *basetypes.Edge, targetName string) bool {
	if call == nil || repoutils.IsUnresolvedTarget(call.To) {
		return false
	}
	tn := basetypes.ParseUnifiedNodeID(call.To)
	method := tn.Method
	if method == "" {
		method = tn.Name
	}
	return method == targetName
}

// promoteEdgeResolutionFromCall promotes the confidence and origin of the dataflow edge at the same callsite to the resolved call edge.
func promoteEdgeResolutionFromCall(edge, call *basetypes.Edge) bool {
	if edge == nil || call == nil || edge.Origin == call.Origin {
		return false
	}
	copyEdgeResolution(edge, call)
	edge.Origin = call.Origin
	return true
}

func copyEdgeResolution(target, source *basetypes.Edge) {
	target.TargetModuleClass = source.TargetModuleClass
	target.ResolutionState = source.ResolutionState
	target.TargetRelation = source.TargetRelation
	target.ResolutionEvidence = source.ResolutionEvidence
	target.BoundaryKind = source.BoundaryKind
}
