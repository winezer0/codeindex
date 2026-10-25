package calltarget

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// cppQualifiedDeclarationProven checks same-file qualified visibility at the actual call position.
func cppQualifiedDeclarationProven(ctx *ResolverContext, edge *basetypes.Edge, node *basetypes.Node, path string) bool {
	if canonicalGraphPath(node.FilePath) != canonicalGraphPath(edge.SourceFile) {
		return cppSourceDeclarationProven(ctx, edge, node)
	}
	if ctx == nil || ctx.lexical == nil {
		return false
	}
	caller := ctx.nodeByID[edge.From]
	if caller == nil || caller.ScopeID != node.ScopeID {
		return false
	}
	index := ctx.lexical.files[importBindingFileKey{scopeID: caller.ScopeID, filePath: canonicalGraphPath(edge.SourceFile)}]
	selected := index.Lookup(path, basetypes.LexicalPosition{Line: edge.Line, Column: edge.SourceCol})
	if selected.State != basetypes.LexicalBound || selected.Dynamic || selected.Binding.Kind != basetypes.LexicalFunction {
		return false
	}
	positions := append([]basetypes.LexicalPosition{selected.Binding.Declaration}, selected.Binding.AdditionalDeclarations...)
	return containsDeclaration(node, positions)
}

// cppSourceDeclarationProven requires a real local or included declaration without borrowing C lookup rules.
func cppSourceDeclarationProven(ctx *ResolverContext, edge *basetypes.Edge, node *basetypes.Node) bool {
	if ctx == nil || ctx.lexical == nil || node == nil || node.Language != basetypes.LanguageCpp {
		return false
	}
	caller := ctx.nodeByID[edge.From]
	if caller == nil || caller.ScopeID != node.ScopeID {
		return false
	}
	if !cppFileSeesDeclaration(ctx, ctx.importBindingFileKeyForEdge(edge), edge.Line, node) {
		return false
	}
	index := ctx.lexical.files[importBindingFileKey{scopeID: node.ScopeID, filePath: canonicalGraphPath(node.FilePath)}]
	bindings, complete := index.FileBindings()
	if !complete {
		return false
	}
	name := node.Name
	if pos := strings.LastIndex(name, "::"); pos >= 0 {
		name = name[pos+2:]
	}
	// Syntax ends are exclusive and may equal the file end. Query a proven
	// declaration's visibility point instead of inventing an in-range offset.
	selected := index.Lookup(name, basetypes.LexicalPosition{Line: node.EndLine, Column: node.EndCol})
	for _, binding := range bindings {
		if binding.Name != name && binding.Name != cppNodeQualifiedName(node) {
			continue
		}
		positions := append([]basetypes.LexicalPosition{binding.Declaration}, binding.AdditionalDeclarations...)
		if containsDeclaration(node, positions) {
			selected = index.LookupNamespace(binding.Name, binding.Namespace, binding.VisibleFrom)
			break
		}
	}
	if selected.State != basetypes.LexicalBound || selected.Dynamic || selected.Binding.Implicit {
		return false
	}
	kind := basetypes.LexicalFunction
	if node.Kind == basetypes.KindType || node.Kind == basetypes.KindInterface {
		kind = basetypes.LexicalType
	} else if node.Kind == basetypes.KindField {
		kind = basetypes.LexicalField
	} else if node.Kind != basetypes.KindFunction && node.Kind != basetypes.KindMethod {
		return false
	}
	if selected.Binding.Kind != kind {
		return false
	}
	positions := append([]basetypes.LexicalPosition{selected.Binding.Declaration}, selected.Binding.AdditionalDeclarations...)
	return containsDeclaration(node, positions)
}

// cppFileSeesDeclaration checks same-file or explicit earlier inclusion of the exact declaration unit.
func cppFileSeesDeclaration(ctx *ResolverContext, key importBindingFileKey, line int, node *basetypes.Node) bool {
	if canonicalGraphPath(node.FilePath) == key.filePath {
		return true
	}
	for _, binding := range ctx.bindingsByFile[key] {
		if binding.Language == basetypes.LanguageCpp && node.UnitID != "" && binding.TargetUnitID == node.UnitID && binding.ResolutionState == basetypes.ResolutionResolved && binding.StartLine > 0 && binding.StartLine < line {
			return true
		}
	}
	return false
}
