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
func ResolveLanguageBuiltins(ctx context.Context, g graph_store.ContextGraphWriter) (int, error) {
	count := 0
	edges, err := graph_store.ReadEdgesByKindStrict(ctx, g, basetypes.EdgeCalls)
	if err != nil {
		return 0, err
	}
	for e := range edges {
		if e == nil {
			continue
		}
		tn, ok, err := languageBuiltinTarget(ctx, g, e)
		if err != nil {
			return count, err
		}
		if !ok {
			continue
		}
		canonID := tn.ToNodeID()
		if err := ensureLanguageBuiltinNode(ctx, g, tn, canonID); err != nil {
			return count, err
		}
		if e.To == canonID {
			continue
		}
		e.Confidence = resolverconfidence.ExactTarget
		e.Origin = basetypes.OriginASTResolved
		changed, err := graph_store.RewriteEdgeTarget(ctx, g, e, canonID)
		if err != nil {
			return count, err
		}
		if !changed {
			continue
		}
		count++
	}
	return count, nil
}

func languageBuiltinTarget(ctx context.Context, g graph_store.ContextReader, e *basetypes.Edge) (basetypes.ToNode, bool, error) {
	targetNode := basetypes.ParseUnifiedNodeID(e.To)
	if targetNode.IsResolved {
		return basetypes.ToNode{}, false, nil
	}
	lang := targetNode.Language
	if lang == "" {
		var err error
		lang, err = callerLanguage(ctx, g, e.From)
		if err != nil {
			return basetypes.ToNode{}, false, err
		}
	}
	if lang == "" {
		return basetypes.ToNode{}, false, nil
	}
	tn, ok := lookupLanguageBuiltinToNode(lang, targetNode)
	return tn, ok, nil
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

func ensureLanguageBuiltinNode(ctx context.Context, g graph_store.ContextGraphWriter, tn basetypes.ToNode, canonID string) error {
	node, err := graph_store.ReadNodeStrict(ctx, g, canonID)
	if err != nil {
		return err
	}
	if node != nil {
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

func callerLanguage(ctx context.Context, g graph_store.ContextReader, nodeID string) (string, error) {
	n, err := graph_store.ReadNodeStrict(ctx, g, nodeID)
	if err != nil {
		return "", err
	}
	if n == nil {
		return "", nil
	}
	if n.Language != "" {
		return n.Language, nil
	}
	// Fallback: try meta.
	if n.Meta != nil {
		if lang, ok := n.Meta[basetypes.MetaLanguage].(string); ok {
			return lang, nil
		}
	}
	return "", nil
}
