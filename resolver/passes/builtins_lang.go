package passes

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	resolverconfidence "github.com/winezer0/codeindex/resolver/confidence"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/builtin"
)

// ResolveLanguageBuiltins resolves language-specific builtin identifiers to canonical nodes.
// Returns the number of edges resolved.
func ResolveLanguageBuiltins(ctx context.Context, g graph_store.Store) int {
	count := 0
	for e := range graph_store.ReadEdgesByKindOrZero(ctx, g, basetypes.EdgeCalls) {
		if e == nil {
			continue
		}
		tn, ok := languageBuiltinTarget(g, e)
		if !ok {
			continue
		}
		canonID := tn.ToNodeID()
		if err := ensureLanguageBuiltinNode(ctx, g, tn, canonID); err != nil {
			return count
		}
		changed, err := graph_store.RewriteEdgeTarget(ctx, g, e, canonID)
		if err != nil || !changed {
			continue
		}
		e.Confidence = resolverconfidence.ExactTarget
		e.Origin = basetypes.OriginASTResolved
		count++
	}
	return count
}

func languageBuiltinTarget(g graph_store.Store, e *basetypes.Edge) (basetypes.ToNode, bool) {
	targetNode := basetypes.ParseUnifiedNodeID(e.To)
	if targetNode.IsResolved {
		return basetypes.ToNode{}, false
	}
	lang := targetNode.Language
	if lang == "" {
		lang = callerLanguage(g, e.From)
	}
	if lang == "" {
		return basetypes.ToNode{}, false
	}
	return lookupLanguageBuiltinToNode(lang, targetNode)
}

func lookupLanguageBuiltinToNode(lang string, target basetypes.ToNode) (basetypes.ToNode, bool) {
	for _, name := range builtinNameCandidates(target) {
		if !builtin.IsBuiltin(lang, name) {
			continue
		}
		return basetypes.ToNode{
			NodeKind:   basetypes.KindBuiltin,
			Name:       name,
			TypeName:   simpleBuiltinType(target.TypeName),
			Method:     target.Method,
			PkgName:    target.PkgName,
			Language:   lang,
			ArgCount:   target.ArgCount,
			IsResolved: true,
		}, true
	}
	return basetypes.ToNode{}, false
}

func builtinNameCandidates(target basetypes.ToNode) []string {
	name := target.Name
	method := target.Method
	typeName := simpleBuiltinType(target.TypeName)
	out := make([]string, 0, 4)
	if name != "" {
		out = append(out, name)
	}
	if typeName != "" && method != "" {
		out = append(out, typeName+"."+method)
	}
	if method != "" {
		out = append(out, method, "*."+method)
	}
	return out
}

func simpleBuiltinType(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if idx := strings.LastIndexAny(name, ".:"); idx >= 0 {
		name = name[idx+1:]
	}
	return strings.TrimSpace(name)
}

func ensureLanguageBuiltinNode(ctx context.Context, g graph_store.Store, tn basetypes.ToNode, canonID string) error {
	if graph_store.ReadNodeOrZero(ctx, g, canonID) != nil {
		return nil
	}
	return g.AddNodeContext(ctx, &basetypes.Node{
		ID:       canonID,
		Kind:     tn.NodeKind,
		Name:     tn.Name,
		TypeName: tn.TypeName,
		PkgName:  tn.PkgName,
		Language: tn.Language,
		Meta: map[string]any{
			basetypes.MetaBuiltin: true,
		},
	})
}

func callerLanguage(g graph_store.Store, nodeID string) string {
	n := graph_store.ReadNodeOrZero(context.Background(), g, nodeID)
	if n == nil {
		return ""
	}
	if n.Language != "" {
		return n.Language
	}
	// Fallback: try meta.
	if n.Meta != nil {
		if lang, ok := n.Meta[basetypes.MetaLanguage].(string); ok {
			return lang
		}
	}
	return ""
}
