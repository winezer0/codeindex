package calltarget

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// canonicalCallableTarget follows only an explicit parser-owned callable alias in the same analysis identity.
func canonicalCallableTarget(ctx *ResolverContext, edge *basetypes.Edge) *basetypes.Node {
	if ctx == nil || edge == nil || edge.Kind != basetypes.EdgeCalls {
		return nil
	}
	source := ctx.nodeByID[edge.To]
	if source == nil {
		return nil
	}
	identity, _ := source.Meta[basetypes.MetaCanonicalCallableID].(string)
	target := ctx.nodeByID[identity]
	if target == nil || target.Kind != basetypes.KindClosure || target.ID == source.ID || target.ScopeID != source.ScopeID ||
		target.Language != source.Language || canonicalGraphPath(target.FilePath) != canonicalGraphPath(source.FilePath) {
		return nil
	}
	return target
}

// resolveLexicalCallableValue selects one literal initializer by exact syntax identity, never by closure name.
func resolveLexicalCallableValue(ctx *ResolverContext, edge *basetypes.Edge, name string) bool {
	if ctx == nil || edge == nil {
		return false
	}
	lookup := lexicalLookup(ctx, edge, name)
	if lookup.Deferred || lookup.Dynamic || (lookup.State != basetypes.LexicalBound && lookup.State != basetypes.LexicalUnknown) {
		return false
	}
	if !lexicalValueInvocation(edge, lookup.Binding.TypeName) {
		return false
	}
	selected := lexicalCallableInitializer(ctx, edge, lookup.Binding)
	if selected == nil {
		selected = returnedCallableInitializer(ctx, edge, lookup.Binding)
	}
	if selected == nil {
		return false
	}
	if edge.Meta == nil {
		edge.Meta = make(map[string]any)
	}
	if selectedName, _ := edge.Meta[basetypes.MetaLexicalName].(string); selectedName == "" {
		edge.Meta[basetypes.MetaLexicalName] = name
	}
	_, admitted := admitResolvedDecision(ctx, edge, selected, basetypes.EvidenceLexicalScope, basetypes.OriginASTResolved, basetypes.ResolverReasonResolvedTarget)
	return admitted
}

// lexicalCallableInitializer selects one indexed declaration without scanning names or other files.
func lexicalCallableInitializer(ctx *ResolverContext, edge *basetypes.Edge, binding basetypes.LexicalBindingFact) *basetypes.Node {
	caller := ctx.nodeByID[edge.From]
	if caller == nil || binding.CallableDeclaration == nil || ctx.lexical == nil {
		return nil
	}
	key := lexicalCallableKey{caller.ScopeID, canonicalGraphPath(edge.SourceFile), caller.Language, binding.CallableDeclaration.Identity()}
	candidates := ctx.lexical.callables[key]
	if len(candidates) != 1 || !lexicalSelectedCallable(edge, binding, candidates[0]) {
		return nil
	}
	return candidates[0]
}

const (
	lexicalTypeArguments = "<"
	lexicalTypeQualifier = "."
)

// lexicalValueInvocation separates invoking a selected value from calling one of its members.
func lexicalValueInvocation(edge *basetypes.Edge, receiver string) bool {
	if edge == nil {
		return false
	}
	if lexicalReceiverInvocation(edge, receiver) {
		return true
	}
	// A contextual receiver expression denotes member access, not invocation of the receiver value.
	if expression, _ := edge.Meta[basetypes.MetaJavaTypeExpression].(string); expression != "" {
		return false
	}
	if hasReceiverHint(edge) {
		return false
	}
	for _, key := range []string{basetypes.MetaReceiverPath, basetypes.MetaRustRecv} {
		if value, _ := edge.Meta[key].(string); strings.TrimSpace(value) != "" {
			return false
		}
	}
	return true
}

// lexicalReceiverInvocation requires an exact catalog protocol rather than accepting every member of a lambda object.
func lexicalReceiverInvocation(edge *basetypes.Edge, receiver string) bool {
	if edgeLanguage(edge) != basetypes.LanguageJava {
		return false
	}
	receiver, _, _ = strings.Cut(receiver, lexicalTypeArguments)
	separator := strings.LastIndex(receiver, lexicalTypeQualifier)
	if separator <= 0 {
		return false
	}
	method := toNodeSymbolName(edge.TargetIdentity())
	contract, ok := stdlib.LookupReceiverMethod(basetypes.LanguageJava, receiver[:separator], receiver[separator+1:], method)
	return ok && contract.InvokesReceiver
}
