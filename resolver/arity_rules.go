package resolver

import "github.com/winezer0/parser/basetypes"

// filterCallCandidates filters callable candidates by intersecting call and declaration arity ranges.
func filterCallCandidates(ctx *ResolverContext, e *basetypes.Edge, candidates []*basetypes.Node, lang string) []*basetypes.Node {
	callArity, ok := callArity(e)
	if e == nil || e.Kind != basetypes.EdgeCalls || len(candidates) == 0 {
		return candidates
	}
	out := make([]*basetypes.Node, 0, len(candidates))
	for _, candidate := range candidates {
		if !isCallableCandidate(candidate) {
			continue
		}
		if !ok {
			out = append(out, candidate)
			continue
		}
		declArity, hasDeclaration := declarationArity(ctx, candidate)
		if !hasDeclaration || callArity.Intersects(declArity) {
			out = append(out, candidate)
		}
	}
	return out
}

// FilterCallCandidatesByArity removes callable candidates incompatible with the call arity.
// It is shared with resolver paths that do not build a full ResolverContext.
func FilterCallCandidatesByArity(e *basetypes.Edge, candidates []*basetypes.Node) []*basetypes.Node {
	return filterCallCandidates(nil, e, candidates, "")
}

// callArity reads the argument range at the call site from the edge or unresolved target.
func callArity(e *basetypes.Edge) (basetypes.ArityRange, bool) {
	if e == nil {
		return basetypes.ArityRange{}, false
	}
	if e.ArgCount != nil {
		return *e.ArgCount, true
	}
	target := basetypes.ParseUnifiedNodeID(e.To)
	if target.ArgCount == nil {
		return basetypes.ArityRange{}, false
	}
	return *target.ArgCount, true
}

// declarationArity reads the accepted parameter range from a callable node.
func declarationArity(ctx *ResolverContext, node *basetypes.Node) (basetypes.ArityRange, bool) {
	if node == nil {
		return basetypes.ArityRange{}, false
	}
	if node.ArgCount != nil {
		return *node.ArgCount, true
	}
	return basetypes.ArityRange{}, false
}

// isCallableCandidate reports whether a node can be selected as a call target.
func isCallableCandidate(node *basetypes.Node) bool {
	return node != nil && (node.Kind == basetypes.KindFunction || node.Kind == basetypes.KindMethod)
}

// languageHint prefers the caller language and falls back to the target language.
func languageHint(edge *basetypes.Edge, caller *basetypes.Node) string {
	if caller != nil && caller.Language != "" {
		return caller.Language
	}
	if edge == nil {
		return ""
	}
	return basetypes.ParseUnifiedNodeID(edge.To).Language
}
