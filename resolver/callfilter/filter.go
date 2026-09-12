package callfilter

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/system"
)

// MatchCall matches a call against embedded rules using an optional parser hint.
func (f *Filter) MatchCall(edge *basetypes.Edge, hints ...CallHint) (Match, bool) {
	if f == nil || edge == nil || edge.Kind != basetypes.EdgeCalls {
		return Match{}, false
	}
	var hint CallHint
	if len(hints) > 0 {
		hint = hints[0]
	}
	target, ok := ParseTarget(edge)
	if !ok {
		target = basetypes.ToNodeFromID(edge.To)
		ok = isScopedImportCandidate(edge, target) || hint.Layer != basetypes.SystemLayerNone
	}
	if !ok {
		return Match{}, false
	}
	language := strings.TrimSpace(target.Language)
	if language == "" {
		language = strings.TrimSpace(hint.Language)
	}
	symbol := strings.TrimSpace(targetSymbol(target))
	if symbol == "" {
		symbol = strings.TrimSpace(hint.Symbol)
		if symbol != "" {
			target.Name = symbol
		}
	}
	target.Language = language
	packageName := targetPackage(edge, target)
	if packageName == "" {
		packageName = strings.TrimSpace(hint.Package)
	}
	layer := target.SystemLayer
	if layer == basetypes.SystemLayerNone {
		layer = hint.Layer
	}
	if layer == basetypes.SystemLayerNone && packageName != "" {
		layer = system.ClassifyPackage(language, packageName)
	}
	isBuiltin := layer == basetypes.SystemLayerBuiltin
	if language == "" || symbol == "" || layer == basetypes.SystemLayerNone {
		return Match{}, false
	}
	if !isFilterableExternal(edge, target, layer) && !isBuiltin {
		return Match{}, false
	}
	match, ok := f.MatchTarget(TargetTuple{Language: language, Layer: layer, Package: packageName, Symbol: symbol})
	if ok && layer != basetypes.SystemLayerStdlib {
		return match, ok
	}
	if ok && packageName != "" {
		return match, true
	}
	if packageName == "" || layer != basetypes.SystemLayerStdlib || !validStdlibGlobal(language, packageName, symbol, target.NodeKind) {
		return Match{}, false
	}
	return f.MatchTarget(TargetTuple{Language: language, Layer: layer, Symbol: symbol})
}

func validStdlibGlobal(language, packageName, symbol string, kind basetypes.NodeKind) bool {
	kinds := []basetypes.NodeKind{kind}
	if kind == basetypes.KindMethod {
		kinds = append(kinds, basetypes.KindFunction)
	}
	for _, candidateKind := range kinds {
		decision := system.ValidateIdentity(system.SymbolIdentity{
			Language: language, Layer: basetypes.SystemLayerStdlib,
			Package: packageName, Name: symbol, Kind: candidateKind,
		})
		if decision.Resolved() {
			return true
		}
	}
	return false
}
func isScopedImportCandidate(edge *basetypes.Edge, target basetypes.ToNode) bool {
	if edge == nil || target.IsResolved || target.FilePath == "" || edge.Meta == nil {
		return false
	}
	importPath, _ := edge.Meta[basetypes.MetaImportPath].(string)
	if strings.TrimSpace(importPath) == "" || strings.TrimSpace(target.Name) == "" {
		return false
	}
	return target.PkgName == "" || target.PkgName == importPath
}

// MatchTarget performs an exact normalized language/package/symbol lookup.
func (f *Filter) MatchTarget(target TargetTuple) (Match, bool) {
	if f == nil || target.Language == "" || target.Layer == basetypes.SystemLayerNone || target.Symbol == "" {
		return Match{}, false
	}
	layers := f.index[target.Language]
	if layers == nil || layers[target.Layer] == nil || layers[target.Layer][target.Package] == nil {
		return Match{}, false
	}
	match, ok := layers[target.Layer][target.Package][target.Symbol]
	return match, ok
}
func targetSymbol(target basetypes.ToNode) string {
	return target.SymbolName()
}
func targetPackage(edge *basetypes.Edge, target basetypes.ToNode) string {
	if target.PkgName != "" {
		return target.PkgName
	}
	if edge == nil || edge.Meta == nil {
		return ""
	}
	receiver, _ := edge.Meta["receiver"].(string)
	return strings.TrimSpace(receiver)
}
func isFilterableExternal(edge *basetypes.Edge, target basetypes.ToNode, layer basetypes.SystemLayer) bool {
	if target.FilePath != "" && target.IsResolved {
		return false
	}
	if basetypes.IsExternalEdge(edge) {
		return true
	}
	if layer != basetypes.SystemLayerNone {
		return true
	}
	if target.PkgName == "" && (target.Language == basetypes.LanguageJavaScript || target.Language == basetypes.LanguageTypeScript) {
		// JavaScript-family parsers preserve an unresolved receiver in edge
		// metadata when the receiver cannot be resolved to a declaration.
		return true
	}
	return false
}
