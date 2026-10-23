package calltarget

import (
	"fmt"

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
	directory := canonicalGraphDir(file)
	if language == basetypes.LanguageKotlin {
		directory = ""
	}
	return lexicalPackageKey{scope, directory, name, language}
}

// addLexicalPackageFile aggregates only parser-proven package declaration slots.
func (ctx *ResolverContext) addLexicalPackageFile(node *basetypes.Node, index *lexical.Index) {
	if node.Language != basetypes.LanguageGo && node.Language != basetypes.LanguageKotlin {
		return
	}
	key := lexicalPackageIdentity(node.ScopeID, node.FilePath, node.PkgName, node.Language)
	pkg := ctx.lexical.packages[key]
	if pkg == nil {
		pkg = &lexicalPackage{bindings: make(map[string]basetypes.LexicalBindingFact), declarations: make(map[string]map[string][]basetypes.LexicalPosition)}
		ctx.lexical.packages[key] = pkg
	}
	bindings, complete := index.FileBindings()
	pkg.incomplete = pkg.incomplete || !complete
	for _, binding := range bindings {
		if binding.Kind == basetypes.LexicalImport {
			continue
		}
		if previous, exists := pkg.bindings[binding.Name]; exists && previous.Kind != binding.Kind {
			binding.Kind = basetypes.LexicalUnknown
		}
		pkg.bindings[binding.Name] = binding
		if pkg.declarations[binding.Name] == nil {
			pkg.declarations[binding.Name] = make(map[string][]basetypes.LexicalPosition)
		}
		file := canonicalGraphPath(node.FilePath)
		positions := append([]basetypes.LexicalPosition{binding.Declaration}, binding.AdditionalDeclarations...)
		pkg.declarations[binding.Name][file] = append(pkg.declarations[binding.Name][file], positions...)
	}
}

// containsDeclaration compares real source declarations without guessing by symbol name.
func containsDeclaration(node *basetypes.Node, positions []basetypes.LexicalPosition) bool {
	if identity, ok := node.Meta[basetypes.MetaLexicalDeclaration].(string); ok {
		for _, at := range positions {
			if identity == fmt.Sprintf("%d:%d", at.Line, at.Column) {
				return true
			}
		}
		return false
	}
	for _, at := range positions {
		if node.StartLine == at.Line && node.StartCol <= at.Column && (node.EndLine == 0 || node.EndLine > at.Line || node.EndCol >= at.Column) {
			return true
		}
	}
	return false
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
	declarations := pkg.declarations[selected.Binding.Name]
	file := canonicalGraphPath(edge.SourceFile)
	index := ctx.lexical.files[importBindingFileKey{scopeID: caller.ScopeID, filePath: file}]
	local := index.Lookup(selected.Binding.Name, basetypes.LexicalPosition{Line: edge.Line, Column: edge.SourceCol})
	if local.State != basetypes.LexicalAbsent && local.BoundaryKind != basetypes.LexicalFile && !containsPosition(declarations[file], local.Binding.Declaration) {
		return false, false
	}
	return true, node.ScopeID == caller.ScopeID && node.PkgName == caller.PkgName && containsDeclaration(node, declarations[canonicalGraphPath(node.FilePath)])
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
