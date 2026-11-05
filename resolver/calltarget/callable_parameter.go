package calltarget

import (
	"strings"

	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
)

const phpCallableVariablePrefix = "$"

// resolveLexicalCallableParameter preserves actual callable inputs as bounded, unconfirmed targets.
func resolveLexicalCallableParameter(ctx *ResolverContext, edge *basetypes.Edge, name string) bool {
	if ctx == nil || edge == nil || edge.Kind != basetypes.EdgeCalls {
		return false
	}
	lookup := lexicalLookup(ctx, edge, name)
	if lookup.Binding.Kind != basetypes.LexicalParameter || lookup.Binding.Name == "" {
		return false
	}
	name = lookup.Binding.Name
	if !lexicalValueInvocation(edge, lookup.Binding.TypeName) {
		return false
	}
	var candidates []resolution.Candidate
	if (lookup.State == basetypes.LexicalBound || lookup.State == basetypes.LexicalUnknown) && !lookup.Deferred && len(lookup.Binding.Events) == 0 {
		parameter := callableParameterNode(ctx, edge, lookup.Binding.Name)
		candidates = callableParameterInputs(ctx, parameter)
	}
	target := basetypes.ToNodeFromID(edge.To)
	target.IsResolved, target.SystemLayer = false, basetypes.SystemLayerNone
	queueResolverRetarget(ctx, edge, target.ToNodeID())
	if edge.Meta == nil {
		edge.Meta = make(map[string]any)
	}
	edge.Meta[basetypes.MetaLexicalName] = name
	edge.Meta[basetypes.MetaLexicalState] = lookup.State
	edge.Meta[basetypes.MetaBuiltinShadowed] = true
	edge.Meta[basetypes.MetaFnValueName] = name
	edge.Meta[basetypes.MetaRefContext] = basetypes.RefContextCallback
	edge.Meta[basetypes.MetaCallableParameterCandidate] = true
	edge.ResolutionEvidence &^= basetypes.EvidenceSystemCatalog
	decision := resolution.BoundedCandidateDecision(candidates, basetypes.DefaultPersistedCandidateLimit,
		basetypes.EvidenceLexicalScope, basetypes.OriginASTInferred, basetypes.ResolverReasonUnresolvedTarget)
	decision.Apply(edge)
	return true
}

// callableParameterNode requires one parameter owned by the actual invoking callable.
func callableParameterNode(ctx *ResolverContext, call *basetypes.Edge, name string) *basetypes.Node {
	if edgeLanguage(call) == basetypes.LanguagePHP {
		name = strings.TrimPrefix(name, phpCallableVariablePrefix)
	}
	var selected *basetypes.Node
	for _, edge := range ctx.inEdgesByNode[call.From] {
		node := ctx.nodeByID[edge.From]
		if edge.Kind != basetypes.EdgeParamOf || node == nil || node.Kind != basetypes.KindParam || node.Name != name {
			continue
		}
		if selected != nil && selected.ID != node.ID {
			return nil
		}
		selected = node
	}
	return selected
}

// callableParameterInputs reads only explicit incoming argument facts; missing inputs never confirm absence.
func callableParameterInputs(ctx *ResolverContext, parameter *basetypes.Node) []resolution.Candidate {
	if parameter == nil {
		return nil
	}
	var candidates []resolution.Candidate
	for _, edge := range ctx.inEdgesByNode[parameter.ID] {
		if edge.Kind != basetypes.EdgeArgOf {
			continue
		}
		if node := callableArgumentTarget(ctx, edge); node != nil && parameter.ScopeID != "" && node.ScopeID == parameter.ScopeID && node.Language == parameter.Language {
			candidates = append(candidates, resolution.Candidate{Node: node})
		}
	}
	return candidates
}

// callableArgumentTarget accepts an actual callable node or one exact lexical initializer at the outer call.
func callableArgumentTarget(ctx *ResolverContext, argument *basetypes.Edge) *basetypes.Node {
	node := ctx.nodeByID[argument.From]
	if node == nil {
		return nil
	}
	if node.Kind == basetypes.KindClosure || node.Kind == basetypes.KindFunction {
		return node
	}
	if node.Kind != basetypes.KindVariable && node.Kind != basetypes.KindLocal && node.Kind != basetypes.KindConstant {
		return nil
	}
	caller, _ := argument.Meta[basetypes.MetaCallerCallable].(string)
	name := node.Name
	if node.Language == basetypes.LanguagePHP && !strings.HasPrefix(name, phpCallableVariablePrefix) {
		name = phpCallableVariablePrefix + name
	}
	probe := *argument
	probe.Kind, probe.From = basetypes.EdgeCalls, caller
	probe.Meta = map[string]any{basetypes.MetaLexicalName: name}
	if node.Language == basetypes.LanguageJava {
		probe.Meta[basetypes.MetaLexicalNamespace] = basetypes.LexicalNamespaceValue
	}
	lookup := lexicalLookup(ctx, &probe, name)
	if lookup.State != basetypes.LexicalBound || lookup.Deferred || lookup.Dynamic {
		return nil
	}
	return lexicalCallableInitializer(ctx, &probe, lookup.Binding)
}

// copyCallableParameterContext keeps callback uncertainty on argument and result flow boundaries.
func copyCallableParameterContext(target, call *basetypes.Edge) bool {
	if target == nil || call == nil {
		return false
	}
	owned := call.Meta[basetypes.MetaCallableParameterCandidate] == true
	if !owned && target.Meta[basetypes.MetaCallableParameterCandidate] != true {
		return false
	}
	if target.Meta == nil {
		target.Meta = make(map[string]any)
	}
	changed := false
	for _, key := range []string{basetypes.MetaCallableParameterCandidate, basetypes.MetaFnValueName, basetypes.MetaRefContext} {
		value := call.Meta[key]
		if !owned {
			value = nil
		}
		if target.Meta[key] != value {
			changed = true
		}
		if value == nil {
			delete(target.Meta, key)
		} else {
			target.Meta[key] = value
		}
	}
	return changed
}
