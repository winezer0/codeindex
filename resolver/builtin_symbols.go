package resolver

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/builtin"
)

func (r *Resolver) resolveBuiltinSymbol(ctx *ResolverContext, e *basetypes.Edge, tn basetypes.ToNode, targetName string) (bool, error) {
	if !builtinEligibleEdge(e.Kind) || targetName == "" {
		return false, nil
	}
	language := tn.Language
	if language == "" {
		language = edgeLanguage(e)
	}
	if language == "" {
		var err error
		language, err = resolverCallerLanguage(ctx.context, r.graph, e.From)
		if err != nil {
			return false, err
		}
	}
	builtinKind, ok := builtin.Lookup(language, targetName)
	if language == "" || !ok {
		return false, nil
	}
	toNode := basetypes.ToNode{
		NodeKind:   builtinTargetNodeKind(e.Kind, builtinKind, tn),
		Name:       targetName,
		QualName:   tn.QualName,
		PkgName:    tn.PkgName,
		TypeName:   tn.TypeName,
		Method:     tn.Method,
		Language:   language,
		ScopeID:    tn.ScopeID,
		ArgCount:   tn.ArgCount,
		IsResolved: true,
	}
	if e.Kind == basetypes.EdgeCalls && r.matchBuiltinCall(ctx, e, language, tn.PkgName, targetName, tn.TypeName) {
		return true, nil
	}
	fallback := ctx.nodeByID[e.From]
	if fallback == nil {
		var err error
		fallback, err = graph_store.ReadNodeStrict(ctx.context, r.graph, e.From)
		if err != nil {
			return false, err
		}
	}
	if toNode.ScopeID == "" && fallback != nil {
		toNode.ScopeID = fallback.ScopeID
	}
	if toNode.ScopeID == "" && e.Meta != nil {
		if scopeID, ok := e.Meta[basetypes.MetaScopeID].(string); ok {
			toNode.ScopeID = scopeID
		}
	}
	// Method is an edge-target extension. Persisted Nodes use Name as the
	// canonical symbol field and therefore must not encode Method.
	toNode.Method = ""
	node, err := materializeBuiltinSymbolNode(ctx.context, r.graph, toNode, fallback)
	if err != nil {
		return false, err
	}
	if err := ensureResolverNode(ctx, r.graph, node); err != nil {
		return false, err
	}
	e.Origin = basetypes.OriginASTResolved
	changed := queueResolverRetarget(ctx, e, node.ID)
	if !changed {
		if err := r.graph.PersistEdgeAttributesContext(ctx.context, e); err != nil {
			return false, err
		}
	}
	return true, nil
}

func builtinEligibleEdge(kind basetypes.EdgeKind) bool {
	switch kind {
	case basetypes.EdgeCalls, basetypes.EdgeTypedAs, basetypes.EdgeReturns, basetypes.EdgeThrows, basetypes.EdgeReferences,
		basetypes.EdgeArgOf, basetypes.EdgeAnnotated:
		return true
	default:
		return false
	}
}

func builtinTargetNodeKind(edgeKind basetypes.EdgeKind, builtinKind basetypes.NodeKind, target basetypes.ToNode) basetypes.NodeKind {
	if target.Method != "" || builtinKind == basetypes.KindMethod {
		return basetypes.KindMethod
	}
	switch builtinKind {
	case basetypes.KindType:
		return basetypes.KindType
	case basetypes.KindConstant:
		return basetypes.KindConstant
	case basetypes.KindFunction:
		return basetypes.KindFunction
	}
	if edgeKind == basetypes.EdgeCalls {
		return basetypes.KindFunction
	}
	return basetypes.KindFunction
}

func materializeBuiltinSymbolNode(ctx context.Context, g graph_store.ContextGraphWriter, tn basetypes.ToNode, fallback *basetypes.Node) (*basetypes.Node, error) {
	node, err := graph_store.MaterializeResolvedNode(tn)
	if err != nil {
		return nil, err
	}
	registry, _ := g.(graph_store.ScopeRegistry)
	if err := graph_store.PopulateNodeScopeContext(ctx, registry, node, fallback); err != nil {
		return nil, err
	}
	node.InitID()
	node.Meta = map[string]any{basetypes.MetaBuiltin: true}
	return node, nil
}

func resolverCallerLanguage(ctx context.Context, g graph_store.ContextReader, nodeID string) (string, error) {
	node, err := graph_store.ReadNodeStrict(ctx, g, nodeID)
	if err != nil {
		return "", err
	}
	if node == nil {
		return "", nil
	}
	return node.Language, nil
}
