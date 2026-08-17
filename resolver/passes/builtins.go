package passes

import (
	"context"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/builtin"
)

// ResolveBuiltins resolves Go builtin identifiers (make, new, panic, etc.) to canonical nodes.
func ResolveBuiltins(g graph_store.Store) int {
	count := 0
	for _, e := range graph_store.ReadAllEdges(context.Background(), g) {
		if e.Kind != basetypes.EdgeCalls && e.Kind != basetypes.EdgeReferences {
			continue
		}
		target := builtinTarget(e.To)
		if target == "" {
			continue
		}
		if builtin.IsBuiltin(basetypes.LanguageGo, target) {
			tn := builtin.MakeToNode(basetypes.LanguageGo, target)
			canonID := tn.ToNodeID()
			if !graph_store.RewriteEdgeTarget(g, e, canonID) {
				continue
			}
			if graph_store.ReadNode(context.Background(), g, canonID) == nil {
				g.AddNode(&basetypes.Node{
					ID:       canonID,
					Kind:     tn.NodeKind,
					Name:     tn.Name,
					Language: tn.Language,
					Meta: map[string]any{
						basetypes.MetaBuiltin: true,
					},
				})
			}
			count++
		}
	}
	return count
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
