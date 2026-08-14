package resolver

import (
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// shouldPreserveResolvedExternalCall checks whether a structured external call should be preserved.
func shouldPreserveResolvedExternalCall(edge *basetypes.Edge, target basetypes.ToNode) bool {
	if edge == nil || edge.Kind != basetypes.EdgeCalls {
		return false
	}
	if !target.IsResolved || target.PkgName == "" {
		return false
	}
	if basetypes.IsExternalSource(edge.Source) || basetypes.IsExternalSource(target.Ecosys) {
		return true
	}
	if stdlib.IsStdLib(target.Language, target.PkgName) {
		return true
	}
	// Some parser-produced import targets omit Language; Go import paths are
	// still unambiguous enough to preserve as structured standard-library calls.
	return target.Language == "" && stdlib.IsStdLib(basetypes.LanguageGo, target.PkgName)
}
