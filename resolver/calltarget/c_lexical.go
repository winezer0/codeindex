package calltarget

import "github.com/winezer0/parser/basetypes"

// cLexicalBlocked distinguishes direct function declarations from occupied or uncertain ordinary slots.
func cLexicalBlocked(ctx *ResolverContext, edge *basetypes.Edge, name string) bool {
	if ctx.lexicalLanguage(edge) != basetypes.LanguageC || edge.Kind != basetypes.EdgeCalls {
		return false
	}
	selected := lexicalLookup(ctx, edge, name)
	if selected.State == basetypes.LexicalUnknown || selected.State == basetypes.LexicalUninitialized {
		return true
	}
	return selected.State == basetypes.LexicalBound && selected.Binding.Kind != basetypes.LexicalFunction
}

// cLexicalCandidate confines direct calls to selected declarations and proven header candidates.
func cLexicalCandidate(ctx *ResolverContext, edge *basetypes.Edge, node *basetypes.Node) (bool, bool) {
	if ctx.lexicalLanguage(edge) != basetypes.LanguageC || edge.Kind != basetypes.EdgeCalls || node == nil || node.Kind != basetypes.KindFunction || node.FilePath == "" || isBuiltinNode(node) {
		return false, false
	}
	name := ctx.targetIdentity(edge).Name
	selected := lexicalLookup(ctx, edge, name)
	if cLexicalBlocked(ctx, edge, name) {
		return true, true
	}
	if selected.State == basetypes.LexicalBound {
		positions := append([]basetypes.LexicalPosition{selected.Binding.Declaration}, selected.Binding.AdditionalDeclarations...)
		return canonicalGraphPath(node.FilePath) == canonicalGraphPath(edge.SourceFile) && containsDeclaration(node, positions), true
	}
	if selected.State != basetypes.LexicalAbsent || ctx == nil {
		return false, true
	}
	for _, binding := range ctx.bindingsByFile[ctx.importBindingFileKeyForEdge(edge)] {
		if binding.Language == basetypes.LanguageC && binding.TargetUnitID != "" && binding.TargetUnitID == node.UnitID && binding.ResolutionState == basetypes.ResolutionResolved && cFunctionDeclarationProven(ctx, node) {
			return true, true
		}
	}
	return false, true
}

// cFunctionDeclarationProven reads persisted declaration facts after C's declarator visibility point.
func cFunctionDeclarationProven(ctx *ResolverContext, node *basetypes.Node) bool {
	if ctx == nil || ctx.lexical == nil || node == nil {
		return false
	}
	index := ctx.lexical.files[importBindingFileKey{scopeID: node.ScopeID, filePath: canonicalGraphPath(node.FilePath)}]
	facts, complete := index.FileBindings()
	if !complete {
		return false
	}
	for _, fact := range facts {
		if fact.Name != node.Name || fact.Namespace != "" || fact.Kind != basetypes.LexicalFunction || fact.InitializedAt == nil || fact.Implicit || !containsDeclaration(node, []basetypes.LexicalPosition{fact.Declaration}) {
			continue
		}
		if selected := index.Lookup(fact.Name, fact.VisibleFrom); !selected.Dynamic && selected.State != basetypes.LexicalUnknown {
			return true
		}
	}
	return false
}
