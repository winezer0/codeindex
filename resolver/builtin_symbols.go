package resolver

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/builtin"
)

func (r *Resolver) resolveBuiltinSymbol(e *basetypes.Edge, tn basetypes.ToNode, targetName string) bool {
	if !builtinEligibleEdge(e.Kind) || targetName == "" {
		return false
	}
	language := tn.Language
	if language == "" {
		language = edgeLanguage(e)
	}
	if language == "" {
		language = resolverCallerLanguage(r.graph, e.From)
	}
	if language == "" || !builtin.IsBuiltin(language, targetName) {
		return false
	}
	toNode := basetypes.ToNode{
		NodeKind:   basetypes.KindBuiltin,
		Name:       targetName,
		Language:   language,
		ArgCount:   tn.ArgCount,
		IsResolved: true,
	}
	nodeID := toNode.ToNodeID()
	ensureBuiltinSymbolNode(r.runContext(), r.graph, toNode, nodeID)
	e.To = nodeID
	e.Confidence = ConfidenceExactTarget
	e.Origin = basetypes.OriginASTResolved
	return true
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

func ensureBuiltinSymbolNode(ctx context.Context, g graph_store.Store, tn basetypes.ToNode, nodeID string) {
	if graph_store.ReadNodeOrZero(ctx, g, nodeID) != nil {
		return
	}
	_ = g.AddNodeContext(ctx, &basetypes.Node{
		ID:       nodeID,
		Kind:     tn.NodeKind,
		Name:     tn.Name,
		Language: tn.Language,
		Meta: map[string]any{
			basetypes.MetaBuiltin: true,
		},
	})
}

func resolverCallerLanguage(g graph_store.Store, nodeID string) string {
	node := graph_store.ReadNodeOrZero(context.Background(), g, nodeID)
	if node == nil {
		return ""
	}
	return node.Language
}
