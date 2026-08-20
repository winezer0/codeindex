package callfilter

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// MatchCall matches a structured external or builtin call against embedded rules.
func (f *Filter) MatchCall(edge *basetypes.Edge) (Match, bool) {
	if f == nil || edge == nil || edge.Kind != basetypes.EdgeCalls {
		return Match{}, false
	}
	target, ok := ParseTarget(edge)
	if !ok || target.Language == "" || target.PkgName == "" {
		return Match{}, false
	}
	if !isFilterableExternal(edge, target) && target.NodeKind != basetypes.KindBuiltin {
		return Match{}, false
	}
	return f.MatchTarget(TargetTuple{Language: target.Language, Package: target.PkgName, Symbol: targetSymbol(target)})
}

// MatchBuiltin matches a builtin call using a normalized package hint or a unique rule package.
func (f *Filter) MatchBuiltin(edge *basetypes.Edge, language, packageHint, symbol string) (Match, bool) {
	if f == nil || edge == nil || edge.Kind != basetypes.EdgeCalls {
		return Match{}, false
	}
	if target, ok := ParseTarget(edge); !ok || target.FilePath != "" {
		return Match{}, false
	}
	language = strings.TrimSpace(language)
	symbol = strings.TrimSpace(symbol)
	packageName := strings.TrimSpace(packageHint)
	if packageName == "" {
		packageName = f.uniquePackage(language, symbol)
	}
	if packageName == "" {
		return Match{}, false
	}
	return f.MatchTarget(TargetTuple{Language: language, Package: packageName, Symbol: symbol})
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
	if target.Method != "" {
		return target.Method
	}
	return target.Name
}

func isFilterableExternal(edge *basetypes.Edge, target basetypes.ToNode) bool {
	if basetypes.IsExternalSource(edge.Source) || basetypes.IsExternalSource(target.Ecosys) {
		return true
	}
	if stdlib.IsStdLib(target.Language, target.PkgName) {
		return true
	}
	return target.Language == "" && stdlib.IsStdLib(basetypes.LanguageGo, target.PkgName)
}
