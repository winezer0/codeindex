package calltarget

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/lexical"
)

const phpVariablePrefix = "$"

// returnedCallableInitializer follows a single lexical storage slot through actual factory return facts.
func returnedCallableInitializer(ctx *ResolverContext, call *basetypes.Edge, binding basetypes.LexicalBindingFact) *basetypes.Node {
	caller := ctx.nodeByID[call.From]
	if caller == nil || binding.InitializedAt == nil || len(binding.Events) > 1 || binding.CallableDeclaration != nil {
		return nil
	}
	var selected *basetypes.Node
	var creator basetypes.CallableCreator
	for _, owner := range ctx.inEdgesByNode[caller.ID] {
		local := ctx.nodeByID[owner.From]
		if owner.Kind != basetypes.EdgeMemberOf || !returnedCallableStorage(local, caller, call, binding) {
			continue
		}
		candidate, producer := returnedCallableForStorage(ctx, call, local)
		actualCreator := returnedCallableCreator(ctx, producer)
		if candidate == nil || !actualCreator.Valid() || (selected != nil && (selected.ID != candidate.ID || creator != actualCreator)) {
			return nil
		}
		selected = candidate
		creator = actualCreator
	}
	creator.Apply(call)
	return selected
}

// returnedCallableStorage requires the exact parser declaration inside the calling function.
func returnedCallableStorage(local, caller *basetypes.Node, call *basetypes.Edge, binding basetypes.LexicalBindingFact) bool {
	name := binding.Name
	if caller.Language == basetypes.LanguagePHP {
		name = strings.TrimPrefix(name, phpVariablePrefix)
	}
	return local != nil && local.Kind == basetypes.KindLocal && local.Name == name &&
		local.ScopeID == caller.ScopeID && local.Language == caller.Language &&
		canonicalGraphPath(local.FilePath) == canonicalGraphPath(call.SourceFile) &&
		containsDeclaration(local, []basetypes.LexicalPosition{binding.Declaration})
}

// returnedCallableForStorage rejects competing producers and selects only actual executable returns.
func returnedCallableForStorage(ctx *ResolverContext, call *basetypes.Edge, local *basetypes.Node) (*basetypes.Node, *basetypes.Edge) {
	var selected *basetypes.Node
	var producer *basetypes.Edge
	for _, relation := range ctx.inEdgesByNode[local.ID] {
		if !returnedCallableProducer(relation, call) {
			continue
		}
		candidate := returnedCallableFromFactory(ctx, relation)
		if candidate == nil || (selected != nil && (candidate.ID != selected.ID || returnedCallableCreator(ctx, producer) != returnedCallableCreator(ctx, relation))) {
			return nil, nil
		}
		selected = candidate
		producer = relation
	}
	return selected, producer
}

// returnedCallableProducer requires an owned factory call strictly before this invocation.
func returnedCallableProducer(binding, call *basetypes.Edge) bool {
	return binding.Kind == basetypes.EdgeReturnsTo && binding.Meta[basetypes.MetaReturnsToCall] == true &&
		binding.Meta[basetypes.MetaCallerCallable] == call.From && canonicalGraphPath(binding.SourceFile) == canonicalGraphPath(call.SourceFile) &&
		binding.Line > 0 && binding.SourceCol > 0 && call.Line > 0 && call.SourceCol > 0 &&
		lexical.Before(basetypes.LexicalPosition{Line: binding.Line, Column: binding.SourceCol}, basetypes.LexicalPosition{Line: call.Line, Column: call.SourceCol})
}

// returnedCallableFromFactory accepts one source-proven callable value, never a same-name symbol.
func returnedCallableFromFactory(ctx *ResolverContext, binding *basetypes.Edge) *basetypes.Node {
	var selected *basetypes.Node
	source := binding.From
	if len(ctx.callsiteCalls(binding)) > 0 {
		current := receiverCurrentReturnSource(ctx, binding)
		if current == nil {
			return nil
		}
		source = current.ID
	}
	for _, relation := range ctx.inEdgesByNode[source] {
		if relation.Kind != basetypes.EdgeValueFlow || edgeReturnPosition(relation) != edgeReturnPosition(binding) {
			continue
		}
		node := ctx.nodeByID[relation.From]
		if node == nil || (node.Kind != basetypes.KindClosure && node.Kind != basetypes.KindFunction && node.Kind != basetypes.KindMethod) {
			return nil
		}
		if selected != nil && selected.ID != node.ID {
			return nil
		}
		selected = node
	}
	return selected
}

// returnedCallableCreator binds the environment to the current factory target before result reconciliation.
func returnedCallableCreator(ctx *ResolverContext, producer *basetypes.Edge) basetypes.CallableCreator {
	creator := basetypes.CallableCreatorFromResult(producer)
	if !creator.Valid() {
		return creator
	}
	if current := receiverCurrentReturnSource(ctx, producer); current != nil {
		creator.Callee = current.ID
	} else if len(ctx.callsiteCalls(producer)) > 0 {
		return basetypes.CallableCreator{}
	}
	return creator
}
