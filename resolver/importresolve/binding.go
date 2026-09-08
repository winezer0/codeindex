// Package importresolve selects import bindings using source-order semantics.
package importresolve

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// RequiresExplicitName reports whether a binding cannot expose bare imported symbols.
func RequiresExplicitName(binding graph_store.ImportBinding) bool {
	if binding.LocalName == "" {
		return false
	}
	switch binding.BindingKind {
	case basetypes.ImportBindingKindInclude, basetypes.ImportBindingKindWildcard, basetypes.ImportBindingKindSideEffect:
		return false
	default:
		return true
	}
}

// SelectBindingAt returns the unique highest-priority binding visible at a source position.
func SelectBindingAt(bindings []graph_store.ImportBinding, line, column int) (graph_store.ImportBinding, bool) {
	var best graph_store.ImportBinding
	found := false
	for _, binding := range bindings {
		if !visibleAt(binding, line, column) {
			continue
		}
		comparison := comparePriority(binding, best)
		if found && comparison < 0 {
			continue
		}
		if found && comparison == 0 && conflicts(best, binding) {
			return graph_store.ImportBinding{}, false
		}
		best, found = binding, true
	}
	return best, found
}

// visibleAt reports whether a binding precedes a source position.
func visibleAt(binding graph_store.ImportBinding, line, column int) bool {
	if binding.ResolutionSource == basetypes.ImportBindingSourceUserConfig || line <= 0 {
		return true
	}
	if binding.StartLine != line {
		return binding.StartLine < line
	}
	return column <= 0 || binding.StartCol <= column
}

// comparePriority orders configuration and source occurrence precedence.
func comparePriority(left, right graph_store.ImportBinding) int {
	leftConfigured := left.ResolutionSource == basetypes.ImportBindingSourceUserConfig
	rightConfigured := right.ResolutionSource == basetypes.ImportBindingSourceUserConfig
	if leftConfigured != rightConfigured {
		if leftConfigured {
			return 1
		}
		return -1
	}
	leftPosition := [3]int{left.StartLine, left.StartCol, left.BindingOrdinal}
	rightPosition := [3]int{right.StartLine, right.StartCol, right.BindingOrdinal}
	for index := range leftPosition {
		if leftPosition[index] > rightPosition[index] {
			return 1
		}
		if leftPosition[index] < rightPosition[index] {
			return -1
		}
	}
	return 0
}

// conflicts reports whether equal-priority bindings identify different targets.
func conflicts(left, right graph_store.ImportBinding) bool {
	return left.ImportPath != right.ImportPath || left.ImportedName != right.ImportedName || left.TargetUnitID != right.TargetUnitID
}
