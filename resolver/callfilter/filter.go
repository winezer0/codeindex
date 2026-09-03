package callfilter

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/builtin"
	"github.com/winezer0/parser/langmeta/stdlib"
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
		ok = isParserOwnedStdTarget(target) || isScopedImportCandidate(edge, target)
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
	isBuiltin := isBuiltinTarget(target)
	if packageName == "" && isBuiltin {
		packageName = f.uniquePackage(language, symbol)
	}
	if language == "" || symbol == "" || packageName == "" {
		return Match{}, false
	}
	if match, matched := f.matchParserOwnedStdlibAlias(target, packageName, language, symbol); matched {
		return match, true
	}
	if !isFilterableExternal(edge, target, packageName) && !isBuiltin {
		return Match{}, false
	}
	return f.MatchTarget(TargetTuple{Language: language, Package: packageName, Symbol: symbol})
}
func isBuiltinTarget(target basetypes.ToNode) bool {
	if target.Language == "" || target.FilePath != "" {
		return false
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

func (f *Filter) matchParserOwnedStdlibAlias(target basetypes.ToNode, packageName, language, symbol string) (Match, bool) {
	if packageName != basetypes.XBuiltinPkgName || target.FilePath != "" {
		return Match{}, false
	}
	if !isParserOwnedStdlibSymbol(language, symbol) {
		return Match{}, false
	}
	return f.MatchTarget(TargetTuple{
		Language: language,
		Package:  basetypes.XStdlibPkgName,
		Symbol:   symbol,
	})
}

func isParserOwnedStdlibSymbol(language, symbol string) bool {
	if builtin.IsLanguageIntrinsic(language, symbol) {
		return false
	}
	if stdlib.IsParserOwnedFunction(language, symbol) {
		return true
	}
	if index := strings.LastIndex(symbol, "."); index >= 0 {
		return stdlib.IsParserOwnedFunction(language, symbol[index+1:])
	}
	return false
}

// MatchTarget performs an exact normalized language/package/symbol lookup.
func (f *Filter) MatchTarget(target TargetTuple) (Match, bool) {
	if f == nil || target.Language == "" || target.Package == "" || target.Symbol == "" {
		return Match{}, false
	}
	packages := f.index[target.Language]
	if packages == nil || packages[target.Package] == nil {
		return Match{}, false
	}
	match, ok := packages[target.Package][target.Symbol]
	return match, ok
}
func (f *Filter) uniquePackage(language, symbol string) string {
	var packageName string
	for candidatePackage, symbols := range f.index[language] {
		if _, ok := symbols[symbol]; !ok {
			continue
		}
		if packageName != "" {
			return ""
		}
		packageName = candidatePackage
	}
	return packageName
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
	if basetypes.IsExternalEdge(edge) {
		return true
	}
	if stdlib.IsStdLib(target.Language, packageName) {
		return true
	}
	if target.PkgName == "" && (target.Language == basetypes.LanguageJavaScript || target.Language == basetypes.LanguageTypeScript) {
		// JavaScript-family parsers preserve an unresolved receiver in edge
		// metadata when the receiver cannot be resolved to a declaration.
		return true
	}
	// These parsers use the synthetic stdlib package for language-owned calls,
	// while their resolved nodes do not carry a standard-library source.
	if packageName == basetypes.XStdlibPkgName && isParserStdLanguage(target.Language) {
		return true
	}
	return target.Language == "" && stdlib.IsStdLib(basetypes.LanguageGo, packageName)
}
func isParserStdLanguage(language string) bool {
	switch language {
	case basetypes.LanguageC, basetypes.LanguageCpp, basetypes.LanguageCSharp,
		basetypes.LanguageJava, basetypes.LanguageKotlin, basetypes.LanguageRust:
		return true
	default:
		return false
	}
}
func isParserOwnedStdTarget(target basetypes.ToNode) bool {
	return target.IsResolved && target.PkgName == basetypes.XStdlibPkgName &&
		isParserStdLanguage(target.Language)
}
