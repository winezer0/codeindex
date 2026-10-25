package calltarget

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// cppLexicalBlocked separates ordinary callable selection from receiver and dependent lookup.
func cppLexicalBlocked(ctx *ResolverContext, edge *basetypes.Edge, name string) bool {
	if edgeLanguage(edge) != basetypes.LanguageCpp || edge.Kind != basetypes.EdgeCalls {
		return false
	}
	if edge.Meta[basetypes.MetaLexicalState] == basetypes.LexicalUnknown {
		return true
	}
	selected := lexicalLookup(ctx, edge, name)
	if selected.State == basetypes.LexicalUnknown || selected.State == basetypes.LexicalUninitialized {
		return true
	}
	if hasReceiverHint(edge) || edgeReceiverName(edge) != "" {
		return cppReceiverType(ctx, edge, selected) == ""
	}
	if path := cppQualifiedCallName(edge, selected.Binding); path != "" {
		return selected.State == basetypes.LexicalBound && selected.Binding.Kind != basetypes.LexicalType && selected.Binding.Kind != basetypes.LexicalImport && selected.Binding.Kind != basetypes.LexicalFunction
	}
	if selected.State != basetypes.LexicalBound || selected.Binding.Kind == basetypes.LexicalFunction {
		return false
	}
	if ctx != nil && lexicalSelectedClosure(edge, selected.Binding, ctx.nodeByID[edge.To]) {
		return false
	}
	return basetypes.ToNodeFromID(edge.To).NodeKind != basetypes.KindType || selected.Binding.Kind != basetypes.LexicalType
}

// cppDependentReceiver refuses concrete dispatch through an uninstantiated type parameter.
func cppDependentReceiver(ctx *ResolverContext, edge *basetypes.Edge, binding basetypes.LexicalBindingFact) bool {
	if ctx == nil || ctx.lexical == nil || binding.TypeName == "" {
		return true
	}
	caller := ctx.nodeByID[edge.From]
	if caller == nil {
		return true
	}
	index := ctx.lexical.files[importBindingFileKey{scopeID: caller.ScopeID, filePath: canonicalGraphPath(edge.SourceFile)}]
	typed := index.LookupNamespace(binding.TypeName, basetypes.LexicalNamespaceType, binding.Declaration)
	return typed.State == basetypes.LexicalUnknown || typed.State == basetypes.LexicalBound && typed.Binding.TypeName == ""
}

// cppLexicalCandidate filters exact declarations before overload, namespace or receiver heuristics.
func cppLexicalCandidate(ctx *ResolverContext, edge *basetypes.Edge, node *basetypes.Node) (bool, bool) {
	if edgeLanguage(edge) != basetypes.LanguageCpp || edge.Kind != basetypes.EdgeCalls || node == nil || node.FilePath == "" || isBuiltinNode(node) {
		return false, false
	}
	name := basetypes.ToNodeFromID(edge.To).Name
	if declaration := cppCallDeclaration(ctx, edge, node); declaration != nil {
		return cppLexicalCandidate(ctx, edge, declaration)
	}
	selected := lexicalLookup(ctx, edge, name)
	if cppLexicalBlocked(ctx, edge, name) {
		return true, true
	}
	if node.Kind == basetypes.KindClosure {
		return lexicalSelectedClosure(edge, selected.Binding, node), true
	}
	if path := cppQualifiedCallName(edge, selected.Binding); path != "" {
		return cppNodeQualifiedName(node) == path && cppQualifiedDeclarationProven(ctx, edge, node, path), true
	}
	if hasReceiverHint(edge) || edgeReceiverName(edge) != "" {
		receiver := cppReceiverType(ctx, edge, selected)
		ownerMatches := node.TypeName == receiver || receiverHasScopedAncestor(ctx, edge, receiver, node)
		return ownerMatches && cppSourceDeclarationProven(ctx, edge, node), true
	}
	if selected.State == basetypes.LexicalBound {
		positions := append([]basetypes.LexicalPosition{selected.Binding.Declaration}, selected.Binding.AdditionalDeclarations...)
		return canonicalGraphPath(node.FilePath) == canonicalGraphPath(edge.SourceFile) && containsDeclaration(node, positions), true
	}
	return selected.State == basetypes.LexicalAbsent && node.Kind == basetypes.KindFunction && node.TypeName == "" && cppNodeQualifiedName(node) == node.Name && canonicalGraphPath(node.FilePath) != canonicalGraphPath(edge.SourceFile) && cppSourceDeclarationProven(ctx, edge, node), true
}

// cppQualifiedCallName expands only the selected namespace alias at the real call position.
func cppQualifiedCallName(edge *basetypes.Edge, binding basetypes.LexicalBindingFact) string {
	path, _ := edge.Meta[basetypes.MetaLookupQualifiedName].(string)
	if path == "" && binding.Kind == basetypes.LexicalImport && strings.Contains(binding.TypeName, "::") {
		return strings.TrimPrefix(binding.TypeName, "::")
	}
	path = strings.TrimPrefix(path, "::")
	first, tail, qualified := strings.Cut(path, "::")
	if !qualified {
		return ""
	}
	if first == binding.Name && binding.TypeName != "" && (binding.Kind == basetypes.LexicalImport || binding.Kind == basetypes.LexicalType) {
		path = binding.TypeName + "::" + tail
	}
	return path
}

// cppVisibleCallCandidates excludes undiscovered declarations before callable compatibility diagnostics.
func cppVisibleCallCandidates(ctx *ResolverContext, edge *basetypes.Edge, candidates []*basetypes.Node) []*basetypes.Node {
	visible := make([]*basetypes.Node, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate != nil && lexicalCandidateVisible(ctx, edge, candidate) {
			visible = append(visible, candidate)
		}
	}
	return visible
}

// cppNodeQualifiedName retains canonical C++ namespace and member paths.
func cppNodeQualifiedName(node *basetypes.Node) string {
	if node.QualName != "" {
		return strings.TrimPrefix(node.QualName, "::")
	}
	if node.TypeName != "" {
		return node.TypeName + "::" + node.Name
	}
	return node.Name
}
