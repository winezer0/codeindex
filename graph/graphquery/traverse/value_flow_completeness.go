package traverse

import (
	"context"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/parser/basetypes"
)

type valueFlowGapCacheKey struct{}

type valueFlowGapCache struct {
	limit   int
	entries map[string][]QueryGap
}

// withValueFlowGapCache bounds diagnostic reuse to one query and its existing node budget.
func withValueFlowGapCache(ctx context.Context, limit int) context.Context {
	return context.WithValue(ctx, valueFlowGapCacheKey{}, &valueFlowGapCache{limit: limit, entries: make(map[string][]QueryGap)})
}

// valueFlowCompletenessGaps surfaces persisted parser losses without manufacturing paths.
func (e *Engine) valueFlowCompletenessGaps(ctx context.Context, ids []string) ([]QueryGap, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	ids = uniqueStrings(ids)
	cache, _ := ctx.Value(valueFlowGapCacheKey{}).(*valueFlowGapCache)
	missing := make([]string, 0, len(ids))
	for _, id := range ids {
		if cache == nil {
			missing = append(missing, id)
		} else if _, known := cache.entries[id]; !known {
			missing = append(missing, id)
		}
	}
	var nodes map[string]*basetypes.Node
	if len(missing) > 0 {
		var err error
		nodes, err = e.view.ContextReader().GetNodesByIDsContext(ctx, missing)
		if err != nil {
			return nil, err
		}
	}
	var gaps []QueryGap
	for _, id := range ids {
		var nodeGaps []QueryGap
		known := false
		if cache != nil {
			nodeGaps, known = cache.entries[id]
		}
		if !known {
			var err error
			nodeGaps, err = valueFlowNodeGaps(nodes[id], id)
			if err != nil {
				return nil, err
			}
			if cache != nil && len(cache.entries) < cache.limit {
				cache.entries[id] = nodeGaps
			}
		}
		for _, gap := range nodeGaps {
			gaps = appendQueryGap(gaps, gap)
		}
	}
	return gaps, nil
}

// valueFlowNodeGaps is the sole conversion from persisted diagnostics to query gaps.
func valueFlowNodeGaps(node *basetypes.Node, id string) ([]QueryGap, error) {
	diagnostics, err := basetypes.ValueFlowDiagnostics(node)
	if err != nil {
		return nil, err
	}
	var gaps []QueryGap
	locatedCodes := make(map[string]bool, len(diagnostics))
	if len(diagnostics) > 0 {
		for _, diagnostic := range diagnostics {
			anchor := diagnostic.NodeID
			if anchor == "" {
				anchor = diagnostic.Symbol
			}
			gaps = appendQueryGap(gaps, QueryGap{Diagnostic: &diagnostic, Code: diagnostic.Code, Scope: analysiscontract.GapScopeQuery, BreakpointNodeID: anchor})
			locatedCodes[diagnostic.Code] = true
		}
	}
	for _, code := range basetypes.ValueFlowGapCodes(node) {
		if locatedCodes[code] {
			continue
		}
		gaps = appendQueryGap(gaps, QueryGap{Code: code, Scope: analysiscontract.GapScopeQuery, BreakpointNodeID: id})
	}
	return gaps, nil
}
