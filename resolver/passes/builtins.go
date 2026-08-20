package passes

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/callfilter"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/builtin"
)

// ResolveBuiltins resolves Go builtin identifiers (make, new, panic, etc.) to canonical nodes.
func ResolveBuiltins(ctx context.Context, g graph_store.ContextGraphWriter) (int, error) {
	filter, err := callfilter.LoadEmbedded()
	if err != nil {
		return 0, err
	}
	count, _, err := ResolveBuiltinsWithFilter(ctx, g, filter)
	return count, err
}

// ResolveBuiltinsWithFilter resolves Go builtins and removes configured low-value calls.
func ResolveBuiltinsWithFilter(ctx context.Context, g graph_store.ContextGraphWriter, filter *callfilter.Filter) (int, callfilter.Stats, error) {
	var stats callfilter.Stats
	if filter == nil {
		var err error
		filter, err = callfilter.LoadEmbedded()
		if err != nil {
			return 0, stats, err
		}
	}
	count := 0
	edges, err := graph_store.ReadAllEdgesStrict(ctx, g)
	if err != nil {
		return 0, stats, err
	}
	var filtered []FilteredCall
	for _, e := range edges {
		if e == nil {
			continue
		}
		if e.Kind != basetypes.EdgeCalls && e.Kind != basetypes.EdgeReferences {
			continue
		}
		target := builtinTarget(e.To)
		if target == "" {
			continue
		}
		if builtin.IsBuiltin(basetypes.LanguageGo, target) {
			tn := builtin.MakeToNode(basetypes.LanguageGo, target)
			if e.Kind == basetypes.EdgeCalls {
				tn.NodeKind = basetypes.KindFunction
			}
			if e.Kind == basetypes.EdgeCalls {
				if match, ok := filter.MatchBuiltin(e, basetypes.LanguageGo, tn.PkgName, tn.Name); ok {
					filtered = append(filtered, FilteredCall{Key: basetypes.EdgeKeyOf(e), Match: match})
					continue
				}
			}
			fallback, err := graph_store.ReadNodeStrict(ctx, g, e.From)
			if err != nil {
				return count, stats, err
			}
			inheritExternalScope(&tn, fallback)
			canonID := tn.ToNodeID()
			changed, err := graph_store.RewriteEdgeTarget(ctx, g, e, canonID)
			if err != nil {
				return count, stats, err
			}
			if !changed {
				continue
			}
			node, err := graph_store.ReadNodeStrict(ctx, g, canonID)
			if err != nil {
				return count, stats, err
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
					return count, stats, err
				}
				if err := g.AddNodeContext(ctx, node); err != nil {
					return count, stats, err
				}
			}
			count++
		}
	}
	cleanupStats, err := RemoveFilteredCalls(ctx, g, filtered)
	if err != nil {
		return count, stats, err
	}
	stats.Merge(cleanupStats)
	return count, stats, nil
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
