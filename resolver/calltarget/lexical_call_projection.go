package calltarget

import (
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
)

// lexicalCallableBlocked dispatches language-specific certainty gates through one authoritative entry point.
func lexicalCallableBlocked(ctx *ResolverContext, edge *basetypes.Edge, name string) bool {
	if ctx != nil && edge != nil {
		selected := lexicalLookup(ctx, edge, name)
		if selected.State == basetypes.LexicalBound && !selected.Deferred && !selected.Dynamic && lexicalSelectedCallable(edge, selected.Binding, ctx.nodeByID[edge.To]) {
			return false
		}
	}
	switch edgeLanguage(edge) {
	case basetypes.LanguageCSharp:
		return csharpLexicalBlocked(ctx, edge, name)
	case basetypes.LanguageRust:
		return rustLexicalBlocked(ctx, edge, name)
	case basetypes.LanguagePHP:
		return phpLexicalBlocked(ctx, edge, name)
	case basetypes.LanguageC:
		return cLexicalBlocked(ctx, edge, name)
	case basetypes.LanguageCpp:
		return cppLexicalBlocked(ctx, edge, name)
	default:
		return false
	}
}

// lexicalSelectedCallable accepts only exact literal or named-reference declaration identity.
func lexicalSelectedCallable(edge *basetypes.Edge, binding basetypes.LexicalBindingFact, candidate *basetypes.Node) bool {
	if lexicalSelectedClosure(edge, binding, candidate) {
		return true
	}
	return edge != nil && candidate != nil && candidate.Kind == basetypes.KindFunction && binding.CallableDeclaration != nil &&
		(binding.Stable || binding.CallableAt != nil) && canonicalGraphPath(candidate.FilePath) == canonicalGraphPath(edge.SourceFile) &&
		candidate.Meta[basetypes.MetaLexicalDeclaration] == binding.CallableDeclaration.Identity()
}

// lexicalSelectedClosure requires persisted initializer identity rather than a callable's name.
func lexicalSelectedClosure(edge *basetypes.Edge, binding basetypes.LexicalBindingFact, candidate *basetypes.Node) bool {
	position := binding.CallableDeclaration
	return edge != nil && (binding.Stable || binding.CallableAt != nil) && position != nil && candidate != nil && candidate.Kind == basetypes.KindClosure &&
		canonicalGraphPath(candidate.FilePath) == canonicalGraphPath(edge.SourceFile) &&
		candidate.StartLine == position.Line && candidate.StartCol == position.Column
}

// lexicalProjectionCall selects the structural call, never a same-line name guess.
func lexicalProjectionCall(ctx *ResolverContext, edge *basetypes.Edge) *basetypes.Edge {
	if ctx == nil || edge == nil || edge.SourceCol <= 0 || edge.Meta[basetypes.MetaAsyncCallbackInvocation] == true {
		return nil
	}
	if edge.Kind != basetypes.EdgeArgOf && (edge.Kind != basetypes.EdgeReturnsTo || edge.Meta[basetypes.MetaReturnsToCall] != true) {
		return nil
	}
	caller, _ := edge.Meta[basetypes.MetaCallerCallable].(string)
	if caller == "" {
		return nil
	}
	var selected *basetypes.Edge
	for _, call := range ctx.callsiteCalls(edge) {
		if call.From != caller || call.SourceCol != edge.SourceCol {
			continue
		}
		if selected != nil && selected.To != call.To {
			return nil
		}
		selected = call
	}
	return selected
}

func alignLexicalUnknownArgument(ctx *ResolverContext, edge *basetypes.Edge) bool {
	if edge == nil || edge.Kind != basetypes.EdgeArgOf {
		return false
	}
	call := lexicalProjectionCall(ctx, edge)
	if call == nil || !basetypes.IsUnresolvedTarget(call.To) {
		return false
	}
	changed := queueResolverRetarget(ctx, edge, call.To)
	if edge.Origin != call.Origin || edge.ResolutionState != call.ResolutionState || edge.ResolutionEvidence != call.ResolutionEvidence || edge.TargetModuleClass != call.TargetModuleClass || edge.TargetRelation != call.TargetRelation || edge.CallBoundaryKind != call.CallBoundaryKind {
		changed = true
	}
	copyEdgeResolution(edge, call)
	edge.Origin = call.Origin
	if edge.Meta[basetypes.MetaCalleeTarget] != call.To {
		edge.Meta[basetypes.MetaCalleeTarget] = call.To
		changed = true
	}
	if _, synthetic := edge.Meta[basetypes.MetaSynthetic]; synthetic {
		delete(edge.Meta, basetypes.MetaSynthetic)
		changed = true
	}
	if resolution.CopyTargetSelectionEvidence(edge, call) {
		changed = true
	}
	if copyCallableParameterContext(edge, call) {
		changed = true
	}
	return changed
}

func alignLexicalCallResult(ctx *ResolverContext, edge *basetypes.Edge) bool {
	if edge == nil || edge.Kind != basetypes.EdgeReturnsTo || edge.Meta[basetypes.MetaAsyncCallbackInvocation] == true {
		return false
	}
	call := lexicalProjectionCall(ctx, edge)
	if call == nil {
		return false
	}
	from := call.To
	if basetypes.IsUnresolvedTarget(from) {
		from = call.From
	}
	changed := edge.From != from
	edge.From = from
	if edge.Meta == nil {
		edge.Meta = make(map[string]any)
	}
	if edge.Meta[basetypes.MetaCalleeTarget] != call.To {
		edge.Meta[basetypes.MetaCalleeTarget] = call.To
		changed = true
	}
	// Resolution attributes describe To (the result destination), not From.
	// Keep them intact when replacing a callee source with a caller placeholder.
	if _, synthetic := edge.Meta[basetypes.MetaSynthetic]; synthetic {
		delete(edge.Meta, basetypes.MetaSynthetic)
		changed = true
	}
	basetypes.ClearCandidateEvidence(edge)
	if copyCallableParameterContext(edge, call) {
		changed = true
	}
	return changed
}
