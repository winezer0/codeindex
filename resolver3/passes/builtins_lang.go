package passes

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/builtin"
)

// ResolveLanguageBuiltins resolves language-specific builtin identifiers to canonical nodes.
// Returns the number of edges resolved.
func ResolveLanguageBuiltins(g graph_store.Store) int {
	count := 0
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil {
			continue
		}
		targetNode := basetypes.ParseUnifiedNodeID(e.To)
		if targetNode.IsResolved || targetNode.Name == "" {
			continue
		}
		if targetNode.NodeKind != "" && targetNode.NodeKind != basetypes.KindFunction {
			continue
		}
		name := targetNode.Name

		// Detect caller language.
		callerLang := callerLanguage(g, e.From)
		if callerLang == "" {
			continue
		}
		if !builtin.IsBuiltin(callerLang, name) {
			continue
		}
		// Ensure builtin node exists.
		tn := builtin.MakeToNode(callerLang, name)
		canonID := tn.ToNodeID()
		if g.GetNode(canonID) == nil {
			g.AddNode(&basetypes.Node{
				ID:       canonID,
				Kind:     tn.NodeKind,
				Name:     tn.Name,
				Language: tn.Language,
				Meta: map[string]any{
					"builtin": true,
				},
			})
		}
		oldTo := e.To
		e.To = canonID
		e.Confidence = 0.95
		e.Origin = basetypes.OriginASTResolved
		g.ReindexEdge(e, oldTo)
		count++
	}
	return count
}

func callerLanguage(g graph_store.Store, nodeID string) string {
	n := g.GetNode(nodeID)
	if n == nil {
		return ""
	}
	if n.Language != "" {
		return n.Language
	}
	// Fallback: try meta.
	if n.Meta != nil {
		if lang, ok := n.Meta["language"].(string); ok {
			return lang
		}
	}
	return ""
}
