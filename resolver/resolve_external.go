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
	if basetypes.IsExternalSource(edge.Source) {
		if edge.Source == basetypes.SourceStd && isCallableTarget(target) {
			return knownStdlibTarget(edge, target)
		}
		return true
	}
	if basetypes.IsExternalSource(target.Ecosys) {
		if target.Ecosys == basetypes.SourceStd && isCallableTarget(target) {
			return knownStdlibTarget(edge, target)
		}
		return true
	}
	if stdlib.IsStdLib(target.Language, target.PkgName) {
		return knownStdlibTarget(edge, target)
	}
	// Some parser-produced import targets omit Language; Go import paths are
	// still unambiguous enough to preserve as structured standard-library calls.
	return target.Language == "" && stdlib.IsStdLib(basetypes.LanguageGo, target.PkgName) && knownStdlibTarget(edge, target)
}

func isCallableTarget(target basetypes.ToNode) bool {
	return target.NodeKind == basetypes.KindFunction || target.NodeKind == basetypes.KindMethod
}

func knownStdlibTarget(edge *basetypes.Edge, target basetypes.ToNode) bool {
	if target.NodeKind != basetypes.KindFunction && target.NodeKind != basetypes.KindMethod {
		return true
	}
	if target.Name == "" && target.Method == "" {
		return false
	}
	language := target.Language
	if language == "" {
		language = basetypes.LanguageGo
	}
	if target.NodeKind == basetypes.KindMethod && target.TypeName == "" {
		return false
	}
	if target.NodeKind == basetypes.KindMethod {
		method, ok := stdlib.LookupReceiverMethod(language, target.PkgName, target.TypeName, externalTargetName(target))
		return ok && stdlib.ArityCompatible(method.ArgCount, edgeCallArgCount(edge, target))
	}
	function, ok := stdlib.LookupFunction(language, target.PkgName, externalTargetName(target))
	return ok && stdlib.ArityCompatible(function.ArgCount, edgeCallArgCount(edge, target))
}

func edgeCallArgCount(edge *basetypes.Edge, target basetypes.ToNode) *basetypes.ArityRange {
	if edge != nil && edge.ArgCount != nil {
		return edge.ArgCount
	}
	return target.ArgCount
}

func externalTargetName(target basetypes.ToNode) string {
	if target.Method != "" {
		return target.Method
	}
	return target.Name
}
