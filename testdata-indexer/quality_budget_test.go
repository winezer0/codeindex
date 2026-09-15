package testdata_indexer_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/parser/basetypes"
)

type edgeResolutionSummary struct {
	Total    int
	Resolved int
	Coverage float64
}

// summarizeEdgeResolution counts concrete edge targets and calculates their coverage.
func summarizeEdgeResolution(edges []*basetypes.Edge) edgeResolutionSummary {
	result := edgeResolutionSummary{}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		result.Total++
		if webUIEdgeResolved(edge) {
			result.Resolved++
		}
	}
	if result.Total > 0 {
		// WebUI displays Math.round(resolved / (resolved + unresolved) * 100).
		result.Coverage = math.Round(float64(result.Resolved) * 100 / float64(result.Total))
	}
	return result
}

// webUIEdgeResolved mirrors graphquery/graphstats.edgeState for in-memory
// regression tests without creating a SQLite database.
func webUIEdgeResolved(edge *basetypes.Edge) bool {
	if edge == nil {
		return false
	}
	if candidateCount(edge) > 0 || len(traverse.ExplicitCandidateNodeIDsFromEdge(edge)) > 0 || len(traverse.CandidateEvidenceFromEdge(edge)) > 0 {
		return false
	}
	return traverse.ResolutionStateOf(edge) == querypolicy.StateResolved
}

func candidateCount(edge *basetypes.Edge) int {
	if edge == nil || edge.Meta == nil {
		return 0
	}
	switch value := edge.Meta[basetypes.MetaCandidateCount].(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	default:
		return 0
	}
}

// requireEdgeResolutionCoverage protects fixture-level edge resolution thresholds.
func requireEdgeResolutionCoverage(t *testing.T, fixture string, edges []*basetypes.Edge, minResolved int, minCoverage float64) {
	t.Helper()
	stats := summarizeEdgeResolution(edges)
	t.Logf("edge_quality fixture=%s resolved=%d total=%d coverage=%.0f%%", fixture, stats.Resolved, stats.Total, stats.Coverage)
	require.GreaterOrEqual(t, stats.Resolved, minResolved,
		"resolved edge count regressed for %s: resolved=%d total=%d", fixture, stats.Resolved, stats.Total)
	require.GreaterOrEqual(t, stats.Coverage, minCoverage,
		"edge resolution coverage regressed for %s: resolved=%d total=%d coverage=%.0f%%", fixture, stats.Resolved, stats.Total, stats.Coverage)
}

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
		target := basetypes.ToNodeFromID(edge.To)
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
	target := basetypes.ToNodeFromID(edge.To)
	if target.NodeKind != basetypes.KindModule || !basetypes.IsExternalEdge(edge) {
		return
	}
	require.Failf(t, "contains edge must not target external module", "%s: %s", lang, weakOriginSample(edge))
}

// requireSpeculativeMetadata verifies that every weak-origin edge carries explainable metadata.
func requireSpeculativeMetadata(t *testing.T, lang string, edge *basetypes.Edge) {
	t.Helper()
	if basetypes.OriginScore(edge.Origin) > 0.4 {
		return
	}
	require.NotNil(t, edge.Meta, "weak-origin edge must carry meta for %s: %s", lang, weakOriginSample(edge))
	require.LessOrEqual(t, basetypes.OriginScore(edge.Origin), 0.4, "low-confidence edge must not exceed score threshold for %s: %s", lang, weakOriginSample(edge))
	require.NotEmpty(t, edge.Meta[basetypes.MetaResolverReason], "weak-origin edge must explain resolver_reason for %s: %s", lang, weakOriginSample(edge))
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
