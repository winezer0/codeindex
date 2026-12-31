package calltarget

import (
	"encoding/json"

	"github.com/winezer0/codeindex/resolver/javacontext"
	"github.com/winezer0/parser/basetypes"
)

// javaContextSources shares immutable parameter indexes per source file within one resolver pass.
type javaContextSources map[importBindingFileKey]*javaContextSource

// source binds contextual projection to the caller's exact graph and file identity.
func (sources javaContextSources) source(ctx *ResolverContext, edge *basetypes.Edge) *javaContextSource {
	anchor := ctx.nodeByID[edge.From]
	if anchor == nil {
		return nil
	}
	key := importBindingFileKey{scopeID: anchor.ScopeID, filePath: canonicalGraphPath(anchor.FilePath)}
	if found := sources[key]; found != nil {
		copy := *found
		copy.anchor = anchor
		return &copy
	}
	source := &javaContextSource{ctx: ctx, anchor: anchor, bindings: javaContextParameters(ctx, anchor), active: make(map[basetypes.LexicalPosition]bool)}
	sources[key] = source
	return source
}

// resolveJavaContextEdge supplies a declared receiver to the existing target resolver.
func (r *Resolver) resolveJavaContextEdge(ctx *ResolverContext, edge *basetypes.Edge, sources javaContextSources) (bool, error) {
	if edge.Kind != basetypes.EdgeCalls || edgeLanguage(edge) != basetypes.LanguageJava {
		return false, nil
	}
	// Source-derived rebinding cannot replace stronger compiler or language-server evidence.
	if basetypes.OriginScore(edge.Origin) > basetypes.OriginScore(basetypes.OriginASTResolved) {
		return false, nil
	}
	if resolveLexicalCallableValue(ctx, edge, toNodeSymbolName(basetypes.ToNodeFromID(edge.To))) {
		return true, nil
	}
	if resolveLexicalCallableParameter(ctx, edge, toNodeSymbolName(basetypes.ToNodeFromID(edge.To))) {
		return true, nil
	}
	if basetypes.IsResolvedTarget(edge.To) {
		return false, nil
	}
	raw, _ := edge.Meta[basetypes.MetaJavaTypeExpression].(string)
	if raw == "" {
		return false, nil
	}
	var expression basetypes.JavaTypeExpression
	if json.Unmarshal([]byte(raw), &expression) != nil {
		return false, nil
	}
	source := sources.source(ctx, edge)
	if source == nil {
		return false, nil
	}
	receiver, ok := (javacontext.Projection{Source: source}).Expression(&expression, 0)
	if !ok || receiver.Name == "" || receiver.Name == javacontext.Wildcard || receiver.Variance != "" {
		return false, nil
	}
	// Persist the proven static receiver even if its requested member remains unresolved.
	basetypes.StampReceiverTypeEvidence(edge.Meta, nil, receiver.Name, basetypes.ReceiverEvidenceTyped)
	if edge.Meta[basetypes.MetaCallableParameterCandidate] == true {
		delete(edge.Meta, basetypes.MetaCallableParameterCandidate)
		delete(edge.Meta, basetypes.MetaFnValueName)
		delete(edge.Meta, basetypes.MetaRefContext)
	}
	delete(edge.Meta, basetypes.MetaBuiltinShadowed)
	delete(edge.Meta, basetypes.MetaReceiverCallSite)
	delete(edge.Meta, basetypes.MetaReceiverFieldPath)
	_, err := r.resolveReceiverCall(ctx, newResolutionRequest(ctx, edge), toNodeSymbolName(basetypes.ToNodeFromID(edge.To)))
	return true, err
}
