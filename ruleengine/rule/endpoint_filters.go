package rule

import "strings"

// Allows checks Rule endpoint kind and package policy independently of application graph DTOs.
func (filters *EndpointFilters) Allows(kind, packageName string) bool {
	if filters == nil {
		return true
	}
	if len(filters.Kinds) > 0 && !kindAllowed(kind, filters.Kinds) {
		return false
	}
	if len(filters.Packages) == 0 {
		return true
	}
	for _, configured := range filters.Packages {
		want := strings.ToLower(strings.TrimSpace(configured))
		if want != "" && strings.Contains(strings.ToLower(packageName), want) {
			return true
		}
	}
	return false
}

// kindAllowed preserves the rule's case-insensitive exact-kind semantics.
func kindAllowed(kind string, allowed []string) bool {
	for _, configured := range allowed {
		if strings.EqualFold(kind, configured) {
			return true
		}
	}
	return false
}
