package resolver

import (
	"strings"

	"github.com/winezer0/codeindex/resolver/passes"
	"github.com/winezer0/parser/basetypes"
)

func (r *Resolver) matchBuiltinCall(ctx *ResolverContext, edge *basetypes.Edge, language, packageName, symbol, typeName string) bool {
	filter, err := r.ensureCallFilter()
	if err != nil || filter == nil || edge == nil || edge.Kind != basetypes.EdgeCalls {
		return false
	}
	candidates := []string{strings.TrimSpace(symbol)}
	if strings.TrimSpace(typeName) != "" && strings.TrimSpace(symbol) != "" {
		candidates = append(candidates, strings.TrimSpace(typeName)+"."+strings.TrimSpace(symbol))
	}
	for _, candidate := range candidates {
		if match, ok := filter.MatchBuiltin(edge, language, packageName, candidate); ok {
			if ctx != nil {
				key := basetypes.EdgeKeyOf(edge)
				if _, exists := ctx.filteredKeys[key]; !exists {
					ctx.filteredKeys[key] = struct{}{}
					ctx.filteredCalls = append(ctx.filteredCalls, passes.FilteredCall{Key: key, Match: match})
				}
			}
			return true
		}
	}
	return false
}

func (ctx *ResolverContext) isFilteredCall(edge *basetypes.Edge) bool {
	if ctx == nil || edge == nil {
		return false
	}
	_, ok := ctx.filteredKeys[basetypes.EdgeKeyOf(edge)]
	return ok
}
