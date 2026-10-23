package calltarget

import "github.com/winezer0/parser/basetypes"

// cFieldCandidate selects a member only after its receiver slot and exact included declaration are proven.
func cFieldCandidate(ctx *ResolverContext, edge *basetypes.Edge) *basetypes.Node {
	if ctx == nil || edgeLanguage(edge) != basetypes.LanguageC || edge.Kind != basetypes.EdgeReads && edge.Kind != basetypes.EdgeWrites {
		return nil
	}
	target := basetypes.ToNodeFromID(edge.To)
	name, _ := edge.Meta[basetypes.MetaLexicalName].(string)
	if target.NodeKind != basetypes.KindField || target.TypeName == "" || name == "" {
		return nil
	}
	receiver := lexicalLookup(ctx, edge, name)
	if receiver.State != basetypes.LexicalBound || receiver.Binding.TypeName != target.TypeName {
		return nil
	}
	var found *basetypes.Node
	for _, node := range ctx.nodesByName[target.Name] {
		if !cFieldDeclarationProven(ctx, edge, node, target.TypeName) {
			continue
		}
		if found != nil && found.ID != node.ID {
			return nil
		}
		found = node
	}
	return found
}

// cFieldDeclarationProven checks member identity within a visible local or resolved header unit.
func cFieldDeclarationProven(ctx *ResolverContext, edge *basetypes.Edge, node *basetypes.Node, owner string) bool {
	if node == nil || node.Kind != basetypes.KindField || node.Language != basetypes.LanguageC || node.TypeName != owner || ctx.lexical == nil {
		return false
	}
	caller := ctx.nodeByID[edge.From]
	if caller == nil || caller.ScopeID != node.ScopeID {
		return false
	}
	visible := canonicalGraphPath(node.FilePath) == canonicalGraphPath(edge.SourceFile)
	for _, binding := range ctx.bindingsByFile[ctx.importBindingFileKeyForEdge(edge)] {
		if binding.Language == basetypes.LanguageC && binding.TargetUnitID != "" && binding.TargetUnitID == node.UnitID && binding.ResolutionState == basetypes.ResolutionResolved {
			visible = true
		}
	}
	if !visible {
		return false
	}
	index := ctx.lexical.files[importBindingFileKey{scopeID: node.ScopeID, filePath: canonicalGraphPath(node.FilePath)}]
	_, complete := index.FileBindings()
	if !complete {
		return false
	}
	at := basetypes.LexicalPosition{Line: node.EndLine, Column: node.EndCol}
	member := index.LookupNamespace(node.Name, basetypes.LexicalNamespaceMember, at)
	return member.State == basetypes.LexicalBound && !member.Dynamic && containsDeclaration(node, []basetypes.LexicalPosition{member.Binding.Declaration})
}
