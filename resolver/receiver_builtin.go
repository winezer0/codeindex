package resolver

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/builtin"
)

type builtinMethodSpec struct {
	pkgName string
	name    string
}

func builtinMethod(receiverType string, methodName string, e *basetypes.Edge) (builtinMethodSpec, bool) {
	language := edgeLanguage(e)
	symbol := receiverType + "." + methodName
	if !builtin.IsBuiltin(language, symbol) {
		return builtinMethodSpec{}, false
	}
	if pkgName := builtinReceiverPkgName(receiverType, language); pkgName != "" {
		return builtinMethodSpec{pkgName: pkgName, name: symbol}, true
	}
	return builtinMethodSpec{pkgName: receiverType, name: symbol}, true
}

func builtinReceiverPkgName(receiverType string, language string) string {
	if receiverType == "Runtime" && (language == basetypes.LanguageJava || language == basetypes.LanguageKotlin) {
		return "java.lang.Runtime"
	}
	return ""
}

func (r *Resolver) resolveBuiltinMethod(ctx *ResolverContext, e *basetypes.Edge, receiverType string, methodName string, spec builtinMethodSpec) (bool, error) {
	language := edgeLanguage(e)
	qualName := spec.pkgName + "." + receiverType + "." + methodName
	if strings.HasSuffix(spec.pkgName, "."+receiverType) {
		qualName = spec.pkgName + "." + methodName
	}
	toNode := basetypes.ToNode{
		NodeKind: basetypes.KindMethod, Name: methodName, QualName: qualName,
		PkgName: spec.pkgName, TypeName: receiverType, Language: language, IsResolved: true,
	}
	fallback := ctx.nodeByID[e.From]
	if fallback == nil {
		var err error
		fallback, err = graph_store.ReadNodeStrict(ctx.context, r.graph, e.From)
		if err != nil {
			return false, err
		}
	}
	// Preserve the standard-library package identity while inheriting only scope.
	if toNode.ScopeID == "" && fallback != nil {
		toNode.ScopeID = fallback.ScopeID
	}
	if toNode.ScopeID == "" && e.Meta != nil {
		if scopeID, ok := e.Meta[basetypes.MetaScopeID].(string); ok {
			toNode.ScopeID = scopeID
		}
	}
	if language == "" && fallback != nil {
		language = fallback.Language
		toNode.Language = language
	}
	if r.matchBuiltinCall(ctx, e, language, spec.pkgName, methodName, receiverType) {
		return true, nil
	}
	e.Origin = basetypes.OriginASTResolved
	node, err := graph_store.MaterializeResolvedNode(toNode)
	if err != nil {
		return false, err
	}
	registry, _ := r.graph.(graph_store.ScopeRegistry)
	if err := graph_store.PopulateNodeScopeContext(ctx.context, registry, node, fallback); err != nil {
		return false, err
	}
	node.ModuleClass = basetypes.ModuleStandardLibrary
	node.ResolutionState = basetypes.ResolutionExternal
	node.DeclarationOrigin = basetypes.DeclarationSynthetic
	node.Meta = syntheticNodeMeta(map[string]any{basetypes.MetaBuiltin: true})
	node.InitID()
	if err := ensureResolverNode(ctx, r.graph, node); err != nil {
		return false, err
	}
	changed := queueResolverRetarget(ctx, e, node.ID)
	if !changed {
		if err := r.graph.PersistEdgeAttributesContext(ctx.context, e); err != nil {
			return false, err
		}
		return false, nil
	}
	return true, nil
}
