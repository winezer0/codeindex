package calltarget

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// lexicalReceiverLocal selects the exact Go value declaration, including captured outer slots.
func lexicalReceiverLocal(ctx *ResolverContext, edge *basetypes.Edge, receiver string) (*basetypes.Node, bool) {
	if edgeLanguage(edge) != basetypes.LanguageGo {
		return nil, false
	}
	lookup := graph_store.CloneEdge(edge)
	if lookup.Meta == nil {
		lookup.Meta = make(map[string]any)
	}
	lookup.Meta[basetypes.MetaLexicalName] = receiver
	delete(lookup.Meta, basetypes.MetaImportLocalName)
	selected := lexicalLookup(ctx, lookup, receiver)
	if selected.State == basetypes.LexicalUnknown {
		return nil, false
	}
	if selected.State != basetypes.LexicalBound || selected.Dynamic || selected.Deferred {
		return nil, true
	}
	caller := ctx.nodeByID[edge.From]
	var found *basetypes.Node
	for _, node := range ctx.nodesByName[receiver] {
		if node == nil || caller == nil || node.ScopeID != caller.ScopeID || canonicalGraphPath(node.FilePath) != canonicalGraphPath(edge.SourceFile) {
			continue
		}
		if node.Kind != basetypes.KindLocal && node.Kind != basetypes.KindVariable && node.Kind != basetypes.KindParam {
			continue
		}
		if !containsDeclaration(node, []basetypes.LexicalPosition{selected.Binding.Declaration}) {
			continue
		}
		if found != nil && found.ID != node.ID {
			return nil, true
		}
		found = node
	}
	return found, true
}
