package calltarget

import (
	"github.com/winezer0/codeindex/resolver/callablepolicy"
	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/system"
)

// lexicalBuiltinShadow consults authoritative file facts before promoting a bare call.
func lexicalBuiltinShadow(ctx *ResolverContext, call *basetypes.Edge, name string) bool {
	if call != nil && system.IsLanguageConstructCall(basetypes.ToNodeFromID(call.To), call) {
		return false
	}
	if ctx != nil && call != nil && supportsLexicalLanguage(edgeLanguage(call)) {
		selected := lexicalLookup(ctx, call, name)
		if selected.State == basetypes.LexicalBound && !selected.Deferred && !selected.Dynamic && !cppLexicalBlocked(ctx, call, name) && lexicalSelectedCallable(call, selected.Binding, ctx.nodeByID[call.To]) {
			return false
		}
	}
	if ctx != nil && call != nil && call.Kind == basetypes.EdgeCalls && lexicalCallableBlocked(ctx, call, name) {
		return true
	}
	if ctx != nil && call != nil && call.Kind == basetypes.EdgeCalls && edgeLanguage(call) == basetypes.LanguageCpp {
		if cppQualifiedCallName(call, lexicalLookup(ctx, call, name).Binding) != "" {
			return false
		}
	}
	if ctx == nil || call == nil || call.Kind != basetypes.EdgeCalls || hasReceiverHint(call) || edgeReceiverName(call) != "" || !supportsLexicalLanguage(edgeLanguage(call)) {
		return false
	}
	target := basetypes.ToNodeFromID(call.To)
	if target.NodeKind == basetypes.KindMethod && edgeLanguage(call) != basetypes.LanguageJava || target.TypeName != "" || target.NodeKind == basetypes.KindType && edgeLanguage(call) != basetypes.LanguageGo {
		return false
	}
	result := lexicalLookup(ctx, call, name)
	if result.State == basetypes.LexicalUnknown && result.Binding.Name == "" {
		if edgeLanguage(call) == basetypes.LanguageJava && call.SourceFile != "" {
			return true
		}
		_, builtin := lookupBuiltinKind(edgeLanguage(call), name, basetypes.KindFunction)
		return builtin
	}
	if result.State == basetypes.LexicalBound && result.Binding.Kind == basetypes.LexicalImport {
		if _, ok := kotlinLexicalImport(ctx, call, result); ok {
			return false
		}
		path, _ := call.Meta[basetypes.MetaImportPath].(string)
		return path == ""
	}
	return result.State != basetypes.LexicalAbsent && !(result.State == basetypes.LexicalBound && result.Binding.Kind == basetypes.LexicalFunction)
}

// resolveVisibleSourceCallable gives scoped source declarations precedence over catalog names.
func (r *Resolver) resolveVisibleSourceCallable(ctx *ResolverContext, edge *basetypes.Edge, name string) bool {
	if edge != nil && system.IsLanguageConstructCall(basetypes.ToNodeFromID(edge.To), edge) {
		return false
	}
	if resolveLexicalCallableValue(ctx, edge, name) {
		return true
	}
	if resolveLexicalCallableParameter(ctx, edge, name) {
		return true
	}
	if resolvePHPSourceFunction(ctx, edge, name) {
		return true
	}
	if (hasReceiverHint(edge) || edgeReceiverName(edge) != "") && !lexicalCallableBlocked(ctx, edge, name) {
		return false
	}
	if lexicalBuiltinShadow(ctx, edge, name) {
		if edge.Meta == nil {
			edge.Meta = make(map[string]any)
		}
		edge.Meta[basetypes.MetaBuiltinShadowed] = true
		if supportsLexicalLanguage(edgeLanguage(edge)) {
			result := lexicalLookup(ctx, edge, name)
			if edgeLanguage(edge) != basetypes.LanguageCpp || edge.Meta[basetypes.MetaLexicalState] != basetypes.LexicalUnknown {
				edge.Meta[basetypes.MetaLexicalState] = result.State
			}
			if selected, _ := edge.Meta[basetypes.MetaLexicalName].(string); selected == "" {
				edge.Meta[basetypes.MetaLexicalName] = name
			}
			if result.Binding.Name == "" {
				delete(edge.Meta, basetypes.MetaBuiltinShadowed)
			}
		}
		edge.ResolutionEvidence &^= basetypes.EvidenceSystemCatalog
		if edgeLanguage(edge) == basetypes.LanguageCSharp || edgeLanguage(edge) == basetypes.LanguageRust || edgeLanguage(edge) == basetypes.LanguagePHP || edgeLanguage(edge) == basetypes.LanguageC || edgeLanguage(edge) == basetypes.LanguageCpp {
			delete(edge.Meta, basetypes.MetaSynthetic)
		}
		target := basetypes.ToNodeFromID(edge.To)
		target.IsResolved, target.SystemLayer = false, basetypes.SystemLayerNone
		queueResolverRetarget(ctx, edge, target.ToNodeID())
		decision := resolution.CandidateDecision(nil, basetypes.EvidenceLexicalScope, basetypes.OriginASTInferred, basetypes.ResolverReasonUnresolvedTarget)
		if edge.Meta[basetypes.MetaLexicalState] == basetypes.LexicalUnknown {
			var candidates []resolution.Candidate
			for _, node := range filterCallCandidates(ctx, edge, ctx.nodesByName[name], edgeLanguage(edge)) {
				candidates = append(candidates, resolution.Candidate{Node: node})
			}
			decision = resolution.BoundedCandidateDecision(candidates, basetypes.DefaultPersistedCandidateLimit, basetypes.EvidenceLexicalScope, basetypes.OriginASTInferred, basetypes.ResolverReasonUnresolvedTarget)
		}
		decision.Apply(edge)
		return true
	}
	result := callresolution.ResolveName(callresolution.NameRequest{
		Target: name, Caller: ctx.nodeByID[edge.From], Index: nameResolutionIndex{ResolverContext: ctx},
		Filter: func(nodes []*basetypes.Node, _ callresolution.NameMatch) []*basetypes.Node {
			var source []*basetypes.Node
			for _, node := range nodes {
				if node != nil && node.FilePath != "" && !isSyntheticNode(node) && !isBuiltinNode(node) {
					source = append(source, node)
				}
			}
			if edgeLanguage(edge) == basetypes.LanguageGo {
				return visibleGoBuiltinShadows(ctx, edge, source)
			}
			return filterCallCandidates(ctx, edge, source, edgeLanguage(edge))
		},
	})
	if result.Match != callresolution.MatchCurrentUnit && result.Match != callresolution.MatchImportedUnit {
		return false
	}
	if edgeLanguage(edge) == basetypes.LanguageGo && len(result.Candidates) > 0 {
		if edge.Meta == nil {
			edge.Meta = make(map[string]any)
		}
		edge.Meta[basetypes.MetaBuiltinShadowed] = true
		compatible := filterCallCandidates(ctx, edge, result.Candidates, basetypes.LanguageGo)
		result.Candidate, result.Candidates = nil, compatible
		if len(compatible) == 1 {
			result.Candidate = compatible[0]
		}
	}
	edge.ResolutionEvidence &^= basetypes.EvidenceSystemCatalog
	if result.Candidate != nil {
		return applyResolvedDecision(ctx, edge, result.Candidate, basetypes.EvidenceLexicalScope, basetypes.OriginASTResolved, basetypes.ResolverReasonResolvedTarget)
	}
	if basetypes.IsResolvedTarget(edge.To) {
		target := basetypes.ToNodeFromID(edge.To)
		target.IsResolved, target.SystemLayer = false, basetypes.SystemLayerNone
		queueResolverRetarget(ctx, edge, target.ToNodeID())
	}
	edge.Origin = basetypes.OriginASTInferred
	annotateCandidateEvidence(ctx, edge, result.Candidates, basetypes.CandidateMatchCodeUnit, basetypes.ResolverReasonByNameCodeUnitAmbiguous, result.UnitID, name)
	return true
}

// visibleGoBuiltinShadows checks lexical visibility before call argument compatibility.
func visibleGoBuiltinShadows(ctx *ResolverContext, edge *basetypes.Edge, nodes []*basetypes.Node) []*basetypes.Node {
	var visible []*basetypes.Node
	for _, node := range nodes {
		if node.Kind == basetypes.KindFunction && node.TypeName == "" && isCallableCandidate(node) && callablePolicyDecision(ctx, edge, node, basetypes.LanguageGo).Compatibility != callablepolicy.Rejected {
			visible = append(visible, node)
		}
	}
	return visible
}
