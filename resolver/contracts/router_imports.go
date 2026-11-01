package contracts

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type routerMountInput struct {
	node     *basetypes.Node
	child    string
	nodes    []*basetypes.Node
	bindings []graph_store.ImportBinding
	exports  map[string][]routerContextKey
}

// routerMountTarget prefers persisted import identity and keeps name-only fallback speculative.
func routerMountTarget(input routerMountInput, local routerContextKey) (routerContextKey, bool) {
	targets, imported := boundRouterMountTargets(input)
	if imported {
		if len(targets) != 1 {
			return routerContextKey{}, false
		}
		return targets[0], true
	}
	short := input.child
	if index := strings.LastIndexByte(short, '.'); index >= 0 {
		short = short[index+1:]
	}
	targets = routerExportsInBoundary(input.exports[short], local)
	if len(targets) == 1 {
		return targets[0], true
	}
	return local, true
}

// boundRouterMountTargets constrains cross-file composition to the exact persisted import unit.
// The boolean also prevents unresolved imports from falling back to unrelated matching names.
func boundRouterMountTargets(input routerMountInput) ([]routerContextKey, bool) {
	parts := strings.Split(input.child, ".")
	var selected *graph_store.ImportBinding
	imported := false
	for _, binding := range input.bindings {
		if binding.FilePath != input.node.FilePath || binding.LocalName != parts[0] ||
			binding.WorkspaceID != input.node.WorkspaceID || binding.ProjectID != input.node.ProjectID || binding.RepoPrefix != input.node.RepoPrefix || binding.ScopeID != input.node.ScopeID {
			continue
		}
		if imported {
			return nil, true
		}
		imported = true
		copy := binding
		selected = &copy
	}
	if !imported || selected == nil {
		return nil, false
	}
	if selected.ResolutionState != basetypes.ResolutionResolved || selected.TargetUnitID == "" {
		return nil, true
	}
	files := make(map[string]bool)
	for _, node := range input.nodes {
		if sameRouteScope(input.node, node) && node.UnitID == selected.TargetUnitID {
			files[node.FilePath] = true
		}
	}
	name := selected.ImportedName
	if len(parts) > 1 {
		name = parts[len(parts)-1]
	}
	var result []routerContextKey
	for exported, values := range input.exports {
		if len(parts) > 1 && exported != name {
			continue
		}
		if len(parts) == 1 && selected.BindingKind == basetypes.ImportBindingKindNamed && exported != name && exported != selected.ExportedName {
			continue
		}
		for _, key := range values {
			key = routerExportFramework(key, routerFactContextKey(input.node, key.scope, key.symbol))
			if files[key.file] && sameRouterBoundary(key, routerFactContextKey(input.node, key.scope, key.symbol)) {
				result = appendUniqueRouterKey(result, key)
			}
		}
	}
	if len(result) > 0 {
		return result, true
	}
	for _, node := range input.nodes {
		if !sameRouteScope(input.node, node) || !files[node.FilePath] || node.Meta[basetypes.MetaRouterSymbol] != name {
			continue
		}
		owner, _ := node.Meta[basetypes.MetaRouterScopeID].(string)
		target := routerFactContextKey(node, owner, name)
		mount := routerFactContextKey(input.node, owner, name)
		if owner != "" && sameRouterBoundary(target, mount) {
			result = appendUniqueRouterKey(result, target)
		}
	}
	return result, true
}

// appendUniqueRouterKey retains distinct possible targets without selecting an arbitrary export.
func appendUniqueRouterKey(values []routerContextKey, key routerContextKey) []routerContextKey {
	for _, value := range values {
		if value == key {
			return values
		}
	}
	return append(values, key)
}
