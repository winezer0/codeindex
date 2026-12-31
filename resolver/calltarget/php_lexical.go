package calltarget

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// phpLexicalBlocked keeps variable calls and uncertain slots separate from ordinary functions.
func phpLexicalBlocked(ctx *ResolverContext, edge *basetypes.Edge, name string) bool {
	if ctx.lexicalLanguage(edge) != basetypes.LanguagePHP {
		return false
	}
	selected, _ := edge.Meta[basetypes.MetaLexicalName].(string)
	if selected == "" && hasReceiverHint(edge) {
		return false
	}
	result := lexicalLookup(ctx, edge, name)
	if result.State == basetypes.LexicalUnknown || result.State == basetypes.LexicalUninitialized {
		return true
	}
	if result.State != basetypes.LexicalBound {
		qualified, _ := edge.Meta[basetypes.MetaLookupQualifiedName].(string)
		return strings.Contains(qualified, "\\") && len(phpSourceFunctions(ctx, edge, name)) == 0
	}
	if hasReceiverHint(edge) || edgeReceiverName(edge) != "" {
		return result.Binding.TypeName == ""
	}
	if result.Binding.Namespace == basetypes.LexicalNamespaceFunction {
		return result.Binding.Kind != basetypes.LexicalFunction && result.Binding.Kind != basetypes.LexicalImport
	}
	if ctx != nil && lexicalSelectedCallable(edge, result.Binding, ctx.nodeByID[edge.To]) {
		return false
	}
	return true
}

// phpLexicalCandidate filters source identities after PHP namespace lookup.
func phpLexicalCandidate(ctx *ResolverContext, edge *basetypes.Edge, node *basetypes.Node) (bool, bool) {
	if ctx.lexicalLanguage(edge) != basetypes.LanguagePHP || node == nil || node.FilePath == "" || isBuiltinNode(node) {
		return false, false
	}
	name := ctx.targetIdentity(edge).Name
	if phpLexicalBlocked(ctx, edge, name) {
		return true, true
	}
	if hasReceiverHint(edge) || edgeReceiverName(edge) != "" {
		return false, false
	}
	selected := lexicalLookup(ctx, edge, name)
	if selected.Binding.CallableDeclaration != nil {
		return lexicalSelectedCallable(edge, selected.Binding, node), true
	}
	if selected.State == basetypes.LexicalBound && selected.Binding.Kind == basetypes.LexicalFunction {
		return canonicalGraphPath(node.FilePath) == canonicalGraphPath(edge.SourceFile) && containsDeclaration(node, []basetypes.LexicalPosition{selected.Binding.Declaration}), true
	}
	for _, candidate := range phpSourceFunctions(ctx, edge, name) {
		if candidate.ID == node.ID {
			return true, true
		}
	}
	return false, true
}
