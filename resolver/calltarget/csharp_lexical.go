package calltarget

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// csharpLexicalBlocked prevents uncertain receiver slots from becoming confirmed calls.
func csharpLexicalBlocked(ctx *ResolverContext, edge *basetypes.Edge, name string) bool {
	if edgeLanguage(edge) != basetypes.LanguageCSharp {
		return false
	}
	if ctx != nil && ctx.lexical != nil {
		if caller := ctx.nodeByID[edge.From]; caller != nil && ctx.lexical.csharpGlobalBoundaries[caller.ScopeID] {
			return true
		}
	}
	selected, _ := edge.Meta[basetypes.MetaLexicalName].(string)
	if csharpCatalogReceiver(ctx, edge) {
		return false
	}
	if selected == "" && (hasReceiverHint(edge) || edgeReceiverName(edge) != "") {
		return false
	}
	result := lexicalLookup(ctx, edge, name)
	if result.State == basetypes.LexicalBound && result.Binding.Kind != basetypes.LexicalFunction && (selected == "" || selected == name) && !hasReceiverHint(edge) && edgeReceiverName(edge) == "" {
		return true
	}
	return result.State == basetypes.LexicalUnknown || result.State == basetypes.LexicalUninitialized || result.Binding.TypeName == "dynamic" || csharpUncertainDeclaredType(ctx, edge, result.Binding)
}

// csharpUncertainDeclaredType keeps generic type parameters distinct from source classes.
func csharpUncertainDeclaredType(ctx *ResolverContext, edge *basetypes.Edge, binding basetypes.LexicalBindingFact) bool {
	if csharpAmbiguousReceiver(ctx, edge, binding.TypeName) {
		return true
	}
	if ctx == nil || ctx.lexical == nil || binding.TypeName == "" {
		return false
	}
	caller := ctx.nodeByID[edge.From]
	if caller == nil {
		return false
	}
	index := ctx.lexical.files[importBindingFileKey{scopeID: caller.ScopeID, filePath: canonicalGraphPath(edge.SourceFile)}]
	typed := index.LookupNamespace(simpleTypeName(binding.TypeName), basetypes.LexicalNamespaceType, binding.Declaration)
	if typed.State == basetypes.LexicalBound {
		return typed.Binding.Kind == basetypes.LexicalType && typed.Binding.TypeName == ""
	}
	return typed.State != basetypes.LexicalAbsent && typed.Binding.Name != ""
}

// csharpAmbiguousReceiver avoids dispatching through noncanonical, same-spelled source types.
func csharpAmbiguousReceiver(ctx *ResolverContext, edge *basetypes.Edge, declared string) bool {
	if ctx == nil {
		return false
	}
	caller := ctx.nodeByID[edge.From]
	if caller == nil {
		return false
	}
	if declared == "" {
		declared, _ = edge.Meta[basetypes.MetaReceiverType].(string)
	}
	selected, _ := edge.Meta[basetypes.MetaLexicalName].(string)
	if declared == "" && (selected == "this" || strings.HasPrefix(selected, "this.")) {
		declared = caller.TypeName
	}
	identities := map[string]bool{}
	for _, node := range ctx.nodesByName[simpleTypeName(declared)] {
		if node.ScopeID == caller.ScopeID && node.Language == basetypes.LanguageCSharp && node.FilePath != "" && (node.Kind == basetypes.KindType || node.Kind == basetypes.KindInterface) {
			identities[node.ID] = true
		}
	}
	return len(identities) > 1
}

// csharpLexicalCandidate checks exact callable declarations before receiver heuristics.
func csharpLexicalCandidate(ctx *ResolverContext, edge *basetypes.Edge, node *basetypes.Node) (bool, bool) {
	if csharpCatalogReceiver(ctx, edge) {
		path, _ := edge.Meta[basetypes.MetaImportPath].(string)
		receiver, _ := edge.Meta[basetypes.MetaReceiverType].(string)
		return node.FilePath == "" && node.SystemLayer == basetypes.SystemLayerStdlib && node.PkgName == path && node.TypeName == receiver, true
	}
	if csharpLexicalBlocked(ctx, edge, basetypes.ToNodeFromID(edge.To).Name) {
		return true, true
	}
	result := lexicalLookup(ctx, edge, basetypes.ToNodeFromID(edge.To).Name)
	if result.State != basetypes.LexicalBound || result.Binding.Kind != basetypes.LexicalFunction {
		return false, false
	}
	positions := append([]basetypes.LexicalPosition{result.Binding.Declaration}, result.Binding.AdditionalDeclarations...)
	return canonicalGraphPath(node.FilePath) == canonicalGraphPath(edge.SourceFile) && containsDeclaration(node, positions), true
}
