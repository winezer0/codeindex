package resolver

import (
	"path/filepath"

	"github.com/winezer0/codeindex/resolver/core"
	"github.com/winezer0/parser/basetypes"
)

func (r *Resolver) resolveFunctionCall(e *basetypes.Edge, funcName string, stats *ResolveStats) {
	callerRepo := r.callerPkgName(e)
	candidates := r.cachedFindNodesByNameInRepo(funcName, callerRepo)
	if len(candidates) == 0 {
		stats.Unresolved++
		return
	}

	// Per-language scope-based static resolver.
	if pick := r.preferScopeCandidate(e, funcName, candidates); pick != nil {
		e.To = pick.ID
		e.Origin = basetypes.OriginASTResolved
		e.Confidence = 0.92
		if e.Meta == nil {
			e.Meta = map[string]any{}
		}
		e.Meta["resolution"] = "scope"
		stats.Resolved++
		return
	}

	// Prefer same-package (same directory) match.
	callerDir := filepath.Dir(e.SourceFile)
	filter := core.MatchKindsInDir(callerDir, basetypes.KindFunction, basetypes.KindMethod)
	if c := core.FirstCandidate(candidates, filter); c != nil {
		e.To = c.ID
		stats.Resolved++
		return
	}

	// Fall back to the first same-repo function/method match.
	filter = core.MatchKinds(basetypes.KindFunction, basetypes.KindMethod)
	if c := core.FirstCandidate(candidates, filter); c != nil {
		e.To = c.ID
		stats.Resolved++
		return
	}

	stats.Unresolved++
}
