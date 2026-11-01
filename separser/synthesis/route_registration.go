package synthesis

import (
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// alignRouteRegistrations fills missing fallback identity only from a unique compatible site.
func alignRouteRegistrations(input []contractmodel.Contract) []contractmodel.Contract {
	result := append([]contractmodel.Contract(nil), input...)
	groups := make(map[contractMergeKey][]int)
	for index, contract := range input {
		if contract.Role != contractmodel.RoleProvider || !isDispatchableRouteType(contract.Type) {
			continue
		}
		key := contractKey(contract)
		key.line, key.column, key.scope, key.framework = 0, 0, "", ""
		groups[key] = append(groups[key], index)
	}
	for _, indexes := range groups {
		for _, index := range indexes {
			result[index] = alignRouteRegistration(input[index], input, indexes)
		}
	}
	return result
}

// alignRouteRegistration leaves incomplete facts separate when multiple sites remain possible.
func alignRouteRegistration(value contractmodel.Contract, all []contractmodel.Contract, indexes []int) contractmodel.Contract {
	key := contractKey(value)
	resolved := key
	for _, index := range indexes {
		candidate := all[index]
		other := contractKey(candidate)
		if !compatibleRouteSite(key, other) || other.line <= 0 {
			continue
		}
		if !compatibleRouteSite(resolved, other) {
			return value
		}
		if resolved.line == 0 {
			resolved.line = other.line
		}
		if resolved.column == 0 {
			resolved.column = other.column
		}
		if resolved.scope == "" {
			resolved.scope = other.scope
		}
		if resolved.framework == "" {
			resolved.framework = other.framework
		}
	}
	if resolved == key {
		return value
	}
	value.Line, value.Column = resolved.line, resolved.column
	value.Meta = graphcopy.CloneMeta(value.Meta)
	if value.Meta == nil {
		value.Meta = make(map[string]any)
	}
	value.Meta[basetypes.MetaRouterScopeID] = resolved.scope
	value.Meta[basetypes.MetaFramework] = resolved.framework
	return value
}

// compatibleRouteSite treats absent location details as unknown, never as conflicting facts.
func compatibleRouteSite(left, right contractMergeKey) bool {
	return (left.line == 0 || right.line == 0 || left.line == right.line) &&
		(left.column == 0 || right.column == 0 || left.column == right.column) &&
		(left.scope == "" || right.scope == "" || left.scope == right.scope) &&
		(left.framework == "" || right.framework == "" || left.framework == right.framework)
}
