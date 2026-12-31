package calltarget

import (
	"go/token"
	"strings"

	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/parser/basetypes"
)

// rustImportedNamespace proves an explicitly imported crate root before catalog free-function dispatch.
func rustImportedNamespace(ctx *ResolverContext, edge *basetypes.Edge, target basetypes.ToNode) (importedSymbol, bool) {
	if ctx == nil || edge == nil || ctx.lexicalLanguage(edge) != basetypes.LanguageRust || edge.Kind != basetypes.EdgeCalls ||
		target.NodeKind != basetypes.KindFunction || target.TypeName == "" || target.Name == "" {
		return importedSymbol{}, false
	}
	parts := strings.Split(target.TypeName, "::")
	for _, part := range parts {
		if !token.IsIdentifier(part) {
			return importedSymbol{}, false
		}
	}
	if len(parts) > 1 && edge.Meta[basetypes.MetaRustPath] != target.TypeName+"::"+target.Name {
		return importedSymbol{}, false
	}
	root := parts[0]
	lookup := *edge
	lookup.Meta = map[string]any{basetypes.MetaLexicalName: root, basetypes.MetaLexicalNamespace: basetypes.LexicalNamespaceType}
	selected := lexicalLookup(ctx, &lookup, root)
	if selected.State != basetypes.LexicalBound || selected.Binding.Kind != basetypes.LexicalImport || !selected.Binding.Stable || selected.Deferred || selected.Dynamic {
		return importedSymbol{}, false
	}
	imported, ok := receiverPathImport(ctx, edge, root)
	if !ok || imported.localName != root || imported.importPath == "" || imported.targetUnitID != "" || imported.resolutionState == basetypes.ResolutionAmbiguous {
		return importedSymbol{}, false
	}
	if len(parts) > 1 {
		imported.importPath += "::" + strings.Join(parts[1:], "::")
	}
	imported.name = target.Name
	return imported, true
}

// rustLexicalBlocked keeps uncertain lexical slots out of dispatch heuristics.
func rustLexicalBlocked(ctx *ResolverContext, edge *basetypes.Edge, name string) bool {
	if ctx.lexicalLanguage(edge) != basetypes.LanguageRust {
		return false
	}
	result := lexicalLookup(ctx, edge, name)
	if result.State == basetypes.LexicalUnknown || result.State == basetypes.LexicalUninitialized {
		return true
	}
	if result.State != basetypes.LexicalBound {
		return false
	}
	if result.Binding.Kind == basetypes.LexicalImport {
		path, _ := edge.Meta[basetypes.MetaImportPath].(string)
		return path == ""
	}
	if !hasReceiverHint(edge) && edgeReceiverName(edge) == "" {
		if ctx != nil && lexicalSelectedCallable(edge, result.Binding, ctx.nodeByID[edge.To]) {
			return false
		}
		return result.Binding.Kind != basetypes.LexicalFunction && result.Binding.Kind != basetypes.LexicalType
	}
	if result.Binding.TypeName == "" {
		if result.Deferred || result.Dynamic || !result.Binding.Stable {
			return true
		}
		request := (&Resolver{}).factoryReceiverRequest(ctx, edge, name)
		return callresolution.InferFactoryReceiver(request).ReceiverType == ""
	}
	return rustGenericReceiver(ctx, edge, result.Binding) || rustAmbiguousReceiver(ctx, edge, result.Binding.TypeName)
}

// Until receiver types carry a declaration ID, homonymous source types remain ambiguous.
func rustAmbiguousReceiver(ctx *ResolverContext, edge *basetypes.Edge, typeName string) bool {
	if ctx == nil {
		return true
	}
	caller := ctx.nodeByID[edge.From]
	if caller == nil {
		return true
	}
	seen := map[string]bool{}
	for _, node := range ctx.nodesByName[simpleTypeName(typeName)] {
		if node.Language == basetypes.LanguageRust && node.ScopeID == caller.ScopeID && (node.Kind == basetypes.KindType || node.Kind == basetypes.KindInterface) && !isSyntheticNode(node) {
			seen[node.ID] = true
		}
	}
	return len(seen) > 1
}

func rustGenericReceiver(ctx *ResolverContext, edge *basetypes.Edge, binding basetypes.LexicalBindingFact) bool {
	if ctx == nil || ctx.lexical == nil {
		return true
	}
	caller := ctx.nodeByID[edge.From]
	if caller == nil {
		return true
	}
	index := ctx.lexical.files[importBindingFileKey{scopeID: caller.ScopeID, filePath: canonicalGraphPath(edge.SourceFile)}]
	selected := index.LookupNamespace(simpleTypeName(binding.TypeName), basetypes.LexicalNamespaceType, binding.Declaration)
	return selected.State == basetypes.LexicalBound && selected.Binding.Kind == basetypes.LexicalType && selected.Binding.TypeName == ""
}

// rustLexicalCandidate uses the selected declaration for unqualified item calls.
func rustLexicalCandidate(ctx *ResolverContext, edge *basetypes.Edge, node *basetypes.Node) (bool, bool) {
	if ctx.lexicalLanguage(edge) != basetypes.LanguageRust || node == nil || node.FilePath == "" || isBuiltinNode(node) {
		return false, false
	}
	name := ctx.targetIdentity(edge).Name
	if rustLexicalBlocked(ctx, edge, name) {
		return true, true
	}
	if hasReceiverHint(edge) || edgeReceiverName(edge) != "" {
		return false, false
	}
	selected := lexicalLookup(ctx, edge, name)
	if selected.State == basetypes.LexicalBound && selected.Binding.CallableDeclaration != nil {
		return lexicalSelectedCallable(edge, selected.Binding, node), true
	}
	if selected.State == basetypes.LexicalBound && selected.Binding.Kind == basetypes.LexicalImport {
		return false, false
	}
	if selected.State != basetypes.LexicalBound || selected.Binding.Kind != basetypes.LexicalFunction {
		return false, true
	}
	positions := append([]basetypes.LexicalPosition{selected.Binding.Declaration}, selected.Binding.AdditionalDeclarations...)
	return canonicalGraphPath(node.FilePath) == canonicalGraphPath(edge.SourceFile) && containsDeclaration(node, positions), true
}

// rustReceiverImportScopeMatches compares persisted module units rather than
// treating a repository prefix as a Rust module name.
func rustReceiverImportScopeMatches(ctx *ResolverContext, edge *basetypes.Edge, candidate *basetypes.Node, receiver string) (bool, bool) {
	if ctx.lexicalLanguage(edge) != basetypes.LanguageRust || qualifiedReceiverPackage(receiver) == "" {
		return false, false
	}
	if ctx == nil || candidate == nil {
		return false, true
	}
	caller := ctx.nodeByID[edge.From]
	if caller == nil || candidate.ScopeID != caller.ScopeID {
		return false, true
	}
	qualifier := qualifiedReceiverPackage(receiver)
	for _, binding := range ctx.BindingsFor(caller) {
		if binding.Language != basetypes.LanguageRust || binding.ImportPath != qualifier || binding.ImportedName != simpleTypeName(rustOuterReceiverType(receiver)) {
			continue
		}
		for _, node := range ctx.NodesInUnit(binding.TargetUnitID, candidate.Name) {
			if node.ID == candidate.ID {
				return true, true
			}
		}
	}
	return false, true
}

// rustOuterReceiverType removes type arguments when selecting methods on a generic receiver.
func rustOuterReceiverType(receiver string) string {
	base, _ := rustOuterTypeSuffix(receiver)
	return base
}

// rustModuleFunction selects a qualified free function through its persisted module unit.
func rustModuleFunction(ctx *ResolverContext, edge *basetypes.Edge, name string) *basetypes.Node {
	if ctx == nil || ctx.lexicalLanguage(edge) != basetypes.LanguageRust || edge.Kind != basetypes.EdgeCalls {
		return nil
	}
	path, _ := edge.Meta[basetypes.MetaRustPath].(string)
	separator := strings.LastIndex(path, "::")
	if separator < 0 {
		return nil
	}
	selected := lexicalLookup(ctx, edge, name)
	if selected.State != basetypes.LexicalBound || selected.Binding.Namespace != basetypes.LexicalNamespaceType {
		return nil
	}
	module := strings.TrimPrefix(path[:separator], "crate::")
	var found *basetypes.Node
	for _, binding := range ctx.BindingsFor(ctx.nodeByID[edge.From]) {
		if binding.Language != basetypes.LanguageRust || binding.BindingKind != basetypes.ImportBindingKindNamespace || binding.TargetUnitID == "" || binding.ResolutionState != basetypes.ResolutionResolved {
			continue
		}
		if module != binding.LocalName && module != strings.TrimPrefix(binding.ImportPath, "crate::") {
			continue
		}
		for _, candidate := range filterCallCandidates(ctx, edge, ctx.NodesInUnit(binding.TargetUnitID, name), basetypes.LanguageRust) {
			if candidate.Kind != basetypes.KindFunction || candidate.TypeName != "" || candidate.ScopeID != ctx.nodeByID[edge.From].ScopeID {
				continue
			}
			if found != nil && found.ID != candidate.ID {
				return nil
			}
			found = candidate
		}
	}
	return found
}
