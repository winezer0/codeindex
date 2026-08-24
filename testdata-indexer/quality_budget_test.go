package testdata_indexer_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

var weakOriginBudgets = map[string]map[string]int{
	basetypes.OriginTextMatched: {
		"cpp":        0,
		"go":         0,
		"java":       0,
		"js":         0,
		"rust":       0,
		"typescript": 0,
	},
	basetypes.OriginSpeculative: {
		"go": 0,
	},
	basetypes.OriginASTInferredFallback: {
		"cpp":        0,
		"go":         0,
		"java":       0,
		"js":         0,
		"rust":       0,
		"typescript": 0,
	},
}

// requireResolvedQualityBudget verifies confirmed edges and validates unresolved boundaries separately.
func requireResolvedQualityBudget(t *testing.T, lang string, edges []*basetypes.Edge) {
	t.Helper()
	counts := map[string]int{}
	var samples []string
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		requireNoUnresolvedEndpoint(t, lang, edge)
		requireNoContainsExternalModule(t, lang, edge)
		requireSpeculativeMetadata(t, lang, edge)
		if !basetypes.IsResolvedTarget(edge.To) {
			continue
		}
		if !isWeakOrigin(edge.Origin) {
			continue
		}
		counts[edge.Origin]++
		if len(samples) < 8 {
			samples = append(samples, weakOriginSample(edge))
		}
	}
	for origin, byLang := range weakOriginBudgets {
		require.LessOrEqual(t, counts[origin], byLang[lang], "unexpected weak origin budget for %s/%s: %v", lang, origin, samples)
	}
}

// requireNoUnresolvedEndpoint verifies that neither endpoint of an edge contains legacy unresolved placeholders.
func requireNoUnresolvedEndpoint(t *testing.T, lang string, edge *basetypes.Edge) {
	t.Helper()
	require.NotContains(t, edge.From, "UNRS::", "resolved edge from must not contain UNRS for %s: %s", lang, weakOriginSample(edge))
	require.False(t, basetypes.IsUnresolvedTarget(edge.From), "resolved edge from must be concrete for %s: %s", lang, weakOriginSample(edge))
	if basetypes.IsUnresolvedTarget(edge.To) {
		target := basetypes.ParseToNode(edge.To)
		require.False(t, target.IsResolved, "unresolved boundary target must remain unresolved for %s: %s", lang, weakOriginSample(edge))
		return
	}
	require.False(t, basetypes.IsUnresolvedTarget(edge.To), "resolved edge to must be concrete for %s: %s", lang, weakOriginSample(edge))
}

// requireNoContainsExternalModule verifies that contains does not directly target external modules.
func requireNoContainsExternalModule(t *testing.T, lang string, edge *basetypes.Edge) {
	t.Helper()
	if edge.Kind != basetypes.EdgeContains {
		return
	}
	target := basetypes.ParseUnifiedNodeID(edge.To)
	if target.NodeKind != basetypes.KindModule || !basetypes.IsExternalSource(target.Ecosys) {
		return
	}
	require.Failf(t, "contains edge must not target external module", "%s: %s", lang, weakOriginSample(edge))
}

// requireSpeculativeMetadata verifies that every low-confidence edge carries explainable metadata.
func requireSpeculativeMetadata(t *testing.T, lang string, edge *basetypes.Edge) {
	t.Helper()
	speculative, _ := edge.Meta[basetypes.MetaSpeculative].(bool)
	if basetypes.OriginScore(edge.Origin) > 0.4 && !speculative {
		return
	}
	require.NotNil(t, edge.Meta, "speculative edge must carry meta for %s: %s", lang, weakOriginSample(edge))
	require.LessOrEqual(t, basetypes.OriginScore(edge.Origin), 0.4, "low-confidence edge must not exceed score threshold for %s: %s", lang, weakOriginSample(edge))
	require.Equal(t, true, speculative, "low-confidence edge must set MetaSpeculative for %s: %s", lang, weakOriginSample(edge))
	require.NotEmpty(t, edge.Meta[basetypes.MetaResolverReason], "speculative edge must explain resolver_reason for %s: %s", lang, weakOriginSample(edge))
}

// isWeakOrigin determines whether an edge origin belongs to the quality risk budget.
func isWeakOrigin(origin string) bool {
	_, ok := weakOriginBudgets[origin]
	return ok
}

// weakOriginSample generates a compact failure sample for weak-origin edges.
func weakOriginSample(edge *basetypes.Edge) string {
	if edge == nil {
		return ""
	}
	from := compactNodeID(edge.From)
	to := compactNodeID(edge.To)
	return fmt.Sprintf("%s:%d %s %s -> %s origin=%s", edge.SourceFile, edge.Line, edge.Kind, from, to, edge.Origin)
}

// compactNodeID compresses node IDs for readable test failure messages.
func compactNodeID(id string) string {
	if len(id) <= 80 {
		return id
	}
	return strings.TrimSpace(id[:77]) + "..."
}
