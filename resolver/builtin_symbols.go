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
	if language == "" || !builtin.IsBuiltin(language, targetName) {
		return false, nil
	}
	toNode := basetypes.ToNode{
		NodeKind:   basetypes.KindBuiltin,
		Name:       targetName,
		Language:   language,
		ArgCount:   tn.ArgCount,
		IsResolved: true,
	}
	nodeID := toNode.ToNodeID()
	if err := ensureBuiltinSymbolNode(ctx.context, r.graph, toNode, nodeID); err != nil {
		return false, err
	}
	e.To = nodeID
	e.Confidence = ConfidenceExactTarget
	e.Origin = basetypes.OriginASTResolved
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

func ensureBuiltinSymbolNode(ctx context.Context, g graph_store.ContextGraphWriter, tn basetypes.ToNode, nodeID string) error {
	node, err := graph_store.ReadNodeStrict(ctx, g, nodeID)
	if err != nil {
		return err
	}
	if node != nil {
		return nil
	}
	return g.AddNodeContext(ctx, &basetypes.Node{
		ID:       nodeID,
		Kind:     tn.NodeKind,
		Name:     tn.Name,
		Language: tn.Language,
		Meta: map[string]any{
			basetypes.MetaBuiltin: true,
		},
	})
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
