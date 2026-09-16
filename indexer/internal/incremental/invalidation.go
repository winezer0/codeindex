package incremental

import (
	"fmt"
	"sort"

	"github.com/winezer0/codeindex/scope"
)

// ScopeGroup groups invalidated paths by their owning code scope.
type ScopeGroup struct {
	Scope scope.CodeScope
	Files []string
}

// GroupByScope resolves invalidation paths into deterministic scope groups.
func GroupByScope(paths []string, resolve func(string) (scope.CodeScope, error)) ([]ScopeGroup, error) {
	if resolve == nil {
		return nil, fmt.Errorf("incremental scope resolver is nil")
	}
	groups := make(map[string]*ScopeGroup)
	for _, file := range paths {
		value, err := resolve(file)
		if err != nil {
			return nil, err
		}
		group := groups[value.ScopeID]
		if group == nil {
			group = &ScopeGroup{Scope: value}
			groups[value.ScopeID] = group
		}
		group.Files = append(group.Files, file)
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := make([]ScopeGroup, 0, len(keys))
	for _, key := range keys {
		result = append(result, *groups[key])
	}
	return result, nil
}
