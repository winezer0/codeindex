package calltarget

import (
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/lexical"
)

// kotlinLexicalImport selects canonical import evidence only for the occupied Kotlin import slot.
func kotlinLexicalImport(ctx *ResolverContext, edge *basetypes.Edge, selected basetypes.LexicalLookup) (importedSymbol, bool) {
	if ctx == nil || edgeLanguage(edge) != basetypes.LanguageKotlin || selected.State != basetypes.LexicalBound || selected.Binding.Kind != basetypes.LexicalImport {
		return importedSymbol{}, false
	}
	imported, ok := ctx.importedSymbolForEdge(edge, selected.Binding.Name)
	if !ok || imported.name == "" || imported.importPath == "" || imported.resolutionState == basetypes.ResolutionAmbiguous {
		return importedSymbol{}, false
	}
	bindings := ctx.bindingsByLocal[ctx.importBindingFileKeyForEdge(edge)][selected.Binding.Name]
	// Kotlin imports share a declaration environment; later imports do not overwrite conflicts.
	for _, binding := range bindings {
		if binding.ImportPath != imported.importPath || binding.ImportedName != imported.name || binding.TargetUnitID != imported.targetUnitID {
			return importedSymbol{}, false
		}
	}
	return imported, len(bindings) > 0
}

// kotlinImportedCandidateVisible excludes names outside the authoritative imported unit.
func kotlinImportedCandidateVisible(ctx *ResolverContext, edge *basetypes.Edge, node *basetypes.Node, selected basetypes.LexicalLookup) bool {
	imported, ok := kotlinLexicalImport(ctx, edge, selected)
	caller := ctx.nodeByID[edge.From]
	return ok && caller != nil && imported.targetUnitID != "" && node.ScopeID == caller.ScopeID && node.UnitID == imported.targetUnitID && node.Name == imported.name
}

// lexicalPackageIdentity preserves Go directories while allowing Kotlin packages across files and directories.
func lexicalPackageIdentity(scope, file, name, language string) lexicalPackageKey {
	return lexical.PackageIdentity(scope, file, name, language)
}

// addLexicalPackageFile aggregates only parser-proven package declaration slots.
func (ctx *ResolverContext) addLexicalPackageFile(node *basetypes.Node, index *lexical.Index) {
	if node.Language != basetypes.LanguageGo && node.Language != basetypes.LanguageKotlin {
		return
	}
	key := lexicalPackageIdentity(node.ScopeID, node.FilePath, node.PkgName, node.Language)
	pkg := ctx.lexical.packages[key]
	if pkg == nil {
		pkg = lexical.NewPackage()
		ctx.lexical.packages[key] = pkg
	}
	pkg.AddFile(node.FilePath, index)
}

// containsDeclaration compares real source declarations without guessing by symbol name.
func containsDeclaration(node *basetypes.Node, positions []basetypes.LexicalPosition) bool {
	return lexical.ContainsDeclaration(node, positions)
}

// kotlinPackageCandidate checks package overload identity after local lookup has selected that environment.
func kotlinPackageCandidate(ctx *ResolverContext, edge *basetypes.Edge, node *basetypes.Node, selected basetypes.LexicalLookup) (bool, bool) {
	if ctx == nil || edge == nil || node == nil {
		return false, false
	}
	caller := ctx.nodeByID[edge.From]
	if caller == nil || ctx.lexical == nil || node.TypeName != "" || node.Kind != basetypes.KindFunction {
		return false, false
	}
	key := lexicalPackageIdentity(caller.ScopeID, edge.SourceFile, caller.PkgName, basetypes.LanguageKotlin)
	pkg := ctx.lexical.packages[key]
	if pkg == nil {
		return false, false
	}
	file := canonicalGraphPath(edge.SourceFile)
	index := ctx.lexical.files[importBindingFileKey{scopeID: caller.ScopeID, filePath: file}]
	local := index.Lookup(selected.Binding.Name, basetypes.LexicalPosition{Line: edge.Line, Column: edge.SourceCol})
	if local.State != basetypes.LexicalAbsent && local.BoundaryKind != basetypes.LexicalFile && !containsPosition(pkg.Declarations(selected.Binding.Name, file), local.Binding.Declaration) {
		return false, false
	}
	return true, node.ScopeID == caller.ScopeID && node.PkgName == caller.PkgName && containsDeclaration(node, pkg.Declarations(selected.Binding.Name, node.FilePath))
}

// containsPosition recognizes a selected declaration without comparing unrelated source ranges.
func containsPosition(positions []basetypes.LexicalPosition, selected basetypes.LexicalPosition) bool {
	for _, position := range positions {
		if position == selected {
			return true
		}
	}
	return false
}
