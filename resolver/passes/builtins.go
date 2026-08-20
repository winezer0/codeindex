package passes

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/builtin"
)

// ResolveBuiltins resolves Go builtin identifiers (make, new, panic, etc.) to canonical nodes.
func ResolveBuiltins(ctx context.Context, g graph_store.ContextGraphWriter) (int, error) {
	count := 0
	edges, err := graph_store.ReadAllEdgesStrict(ctx, g)
	if err != nil {
		return 0, err
	}
	for _, e := range edges {
		if e.Kind != basetypes.EdgeCalls && e.Kind != basetypes.EdgeReferences {
			continue
		}
		target := builtinTarget(e.To)
		if target == "" {
			continue
		}
		if builtin.IsBuiltin(basetypes.LanguageGo, target) {
			tn := builtin.MakeToNode(basetypes.LanguageGo, target)
			fallback, err := graph_store.ReadNodeStrict(ctx, g, e.From)
			if err != nil {
				return count, err
			}
			inheritExternalScope(&tn, fallback)
			canonID := tn.ToNodeID()
			changed, err := graph_store.RewriteEdgeTarget(ctx, g, e, canonID)
			if err != nil {
				return count, err
			}
			if !changed {
				continue
			}
			node, err := graph_store.ReadNodeStrict(ctx, g, canonID)
			if err != nil {
				return count, err
			}
			if node == nil {
				node = &basetypes.Node{
					ID:       canonID,
					Kind:     tn.NodeKind,
					Name:     tn.Name,
					Language: tn.Language,
					Meta: map[string]any{
						basetypes.MetaBuiltin: true,
					},
				}
				registry, _ := g.(graph_store.ScopeRegistry)
				if err := graph_store.PopulateNodeScopeContext(ctx, registry, node, fallback); err != nil {
					return count, err
				}
				if err := g.AddNodeContext(ctx, node); err != nil {
					return count, err
				}
			}
			count++
		}
	}
	return count, nil
}

func builtinTarget(nodeID string) string {
	targetNode := basetypes.ParseToNode(nodeID)
	if targetNode.IsResolved || targetNode.Name == "" {
		return ""
	}
	if targetNode.NodeKind != "" && targetNode.NodeKind != basetypes.KindFunction {
		return ""
	}
	return targetNode.Name
}
