package callfilter

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/builtin"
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
		target = basetypes.ParseUnifiedNodeID(edge.To)
		ok = isScopedImportCandidate(edge, target)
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
	if layer == basetypes.SystemLayerNone {
		layer = system.Classify(language, packageName, symbol)
	}
	isBuiltin := isBuiltinTarget(target) || layer == basetypes.SystemLayerBuiltin
	if language == "" || symbol == "" || layer == basetypes.SystemLayerNone {
		return Match{}, false
	}
	if !isFilterableExternal(edge, target, packageName) && !isBuiltin {
		return Match{}, false
	}
	return f.MatchTarget(TargetTuple{Language: language, Layer: layer, Package: packageName, Symbol: symbol})
}
func isBuiltinTarget(target basetypes.ToNode) bool {
	if target.Language == "" || target.FilePath != "" || target.PkgName != "" {
		return false
	}
	if target.SystemLayer == basetypes.SystemLayerBuiltin {
		return true
	}
	candidates := []string{target.Name}
	if target.Method != "" {
		candidates = append(candidates, target.TypeName+"."+target.Method)
		candidates = append(candidates, "*."+target.Method)
	}
	for _, candidate := range candidates {
		if candidate != "" && builtin.IsBuiltin(target.Language, candidate) {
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
	importedName, _ := edge.Meta[basetypes.MetaImportedName].(string)
	if strings.TrimSpace(importPath) == "" || strings.TrimSpace(importedName) == "" {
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
func isFilterableExternal(edge *basetypes.Edge, target basetypes.ToNode, packageName string) bool {
	if target.FilePath != "" && target.IsResolved {
		return false
	}
	if basetypes.IsExternalEdge(edge) {
		return true
	}
	if system.Classify(target.Language, packageName, target.SymbolName()) != basetypes.SystemLayerNone || target.SystemLayer != basetypes.SystemLayerNone {
		return true
	}
	if target.PkgName == "" && (target.Language == basetypes.LanguageJavaScript || target.Language == basetypes.LanguageTypeScript) {
		// JavaScript-family parsers preserve an unresolved receiver in edge
		// metadata when the receiver cannot be resolved to a declaration.
		return true
	}
	return false
}
