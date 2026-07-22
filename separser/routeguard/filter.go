package routeguard

import (
	"github.com/winezer0/codeindex/pkg/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

// ShouldFilter determines whether a single contract should be filtered.
// Parameter c is the contract to check; returns true if the path is not an HTTP route.
func ShouldFilter(c model.Contract) bool {
	if c.Type != model.ContractHTTP || c.Role != model.RoleProvider {
		return false
	}
	path, ok := c.Meta[basetypes.MetaPath].(string)
	if !ok {
		return false
	}
	return !IsHTTPPath(path)
}

// FilterHTTPPaths filters out non-HTTP path contracts.
// Parameter contracts is the list of contracts; returns the kept list and the number filtered.
func FilterHTTPPaths(contracts []model.Contract) (kept []model.Contract, removed int) {
	kept = make([]model.Contract, 0, len(contracts))
	for _, c := range contracts {
		if ShouldFilter(c) {
			removed++
			continue
		}
		kept = append(kept, c)
	}
	return kept, removed
}
