package passes

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/callfilter"
	"github.com/winezer0/parser/basetypes"
)

// FilteredCall identifies a call edge selected for removal before target materialization.
type FilteredCall struct {
	Key   basetypes.EdgeKey
	Match callfilter.Match
}

// RemoveFilteredCalls removes filtered calls and their directly associated data-flow edges.
func RemoveFilteredCalls(ctx context.Context, g graph_store.ContextGraphWriter, calls []FilteredCall) (callfilter.Stats, error) {
	stats := callfilter.Stats{FilteredCallsByRule: make(map[string]int)}
	if g == nil || len(calls) == 0 {
		return stats, nil
	}
	allEdges, err := graph_store.ReadAllEdgesStrict(ctx, g)
	if err != nil {
		return stats, err
	}
	existing := make(map[basetypes.EdgeKey]struct{}, len(allEdges))
	for _, edge := range allEdges {
		if edge != nil {
			existing[basetypes.EdgeKeyOf(edge)] = struct{}{}
		}
	}
	mainKeys := make(map[basetypes.EdgeKey]struct{}, len(calls))
	relatedKeys := make(map[basetypes.EdgeKey]struct{})
	for _, call := range calls {
		if _, duplicate := mainKeys[call.Key]; duplicate {
			continue
		}
		mainKeys[call.Key] = struct{}{}
		stats.FilteredCallsTotal++
		stats.FilteredCallsByRule[call.Match.RuleID]++
		for _, edge := range allEdges {
			if !sameCallSite(edge, call.Key) || !isRelatedCallEdge(edge) {
				continue
			}
			if relatedEdgeMatches(edge, call.Key) {
				relatedKeys[basetypes.EdgeKeyOf(edge)] = struct{}{}
				continue
			}
			if edge.Kind == basetypes.EdgeArgOf || hasCallEvidence(edge) {
				stats.CleanupSkipped++
			}
		}
	}
	keys := make([]basetypes.EdgeKey, 0, len(mainKeys)+len(relatedKeys))
	expectedRemoved := 0
	for key := range mainKeys {
		keys = append(keys, key)
		if _, exists := existing[key]; exists {
			expectedRemoved++
		}
	}
	for key := range relatedKeys {
		keys = append(keys, key)
		if _, exists := existing[key]; exists {
			expectedRemoved++
			stats.FilteredRelatedEdgesTotal++
		}
	}
	removed, err := g.RemoveEdgesByKeyContext(ctx, keys)
	if err != nil {
		return stats, err
	}
	if removed != expectedRemoved {
		return stats, fmt.Errorf("filtered call cleanup removed %d edges, expected %d", removed, expectedRemoved)
	}
	return stats, nil
}
func isRelatedCallEdge(edge *basetypes.Edge) bool {
	if edge == nil {
		return false
	}
	switch edge.Kind {
	case basetypes.EdgeArgOf:
		return true
	case basetypes.EdgeReturnsTo:
		return hasReturnsToCallMarker(edge)
	default:
		return false
	}
}
func relatedEdgeMatches(edge *basetypes.Edge, callKey basetypes.EdgeKey) bool {
	if edge == nil {
		return false
	}
	if edge.Kind == basetypes.EdgeArgOf && edge.To == callKey.To {
		return true
	}
	if edge.Kind == basetypes.EdgeReturnsTo && edge.From == callKey.To {
		return true
	}
	if edge.Meta == nil {
		return false
	}
	calleeTarget, _ := edge.Meta[basetypes.MetaCalleeTarget].(string)
	if strings.TrimSpace(calleeTarget) == "" {
		return false
	}
	if calleeTarget == callKey.To {
		return true
	}
	return edge.Kind == basetypes.EdgeArgOf && callTargetName(calleeTarget) == callTargetName(callKey.To)
}

func callTargetName(targetID string) string {
	target := basetypes.ToNodeFromID(targetID)
	if target.Method != "" {
		return target.Method
	}
	return target.Name
}
func hasCallEvidence(edge *basetypes.Edge) bool {
	if edge == nil || edge.Meta == nil {
		return false
	}
	if hasReturnsToCallMarker(edge) {
		return true
	}
	calleeTarget, _ := edge.Meta[basetypes.MetaCalleeTarget].(string)
	return strings.TrimSpace(calleeTarget) != ""
}
func hasReturnsToCallMarker(edge *basetypes.Edge) bool {
	if edge == nil || edge.Meta == nil {
		return false
	}
	marked, _ := edge.Meta[basetypes.MetaReturnsToCall].(bool)
	_, hasTarget := edge.Meta[basetypes.MetaCalleeTarget]
	return marked || hasTarget
}
func sameCallSite(edge *basetypes.Edge, callKey basetypes.EdgeKey) bool {
	if edge == nil {
		return false
	}
	if filepath.ToSlash(edge.SourceFile) != filepath.ToSlash(callKey.FilePath) || edgeLine(edge) != callKey.Line {
		return false
	}
	return edge.SourceCol == 0 || callKey.SourceCol == 0 || edge.SourceCol == callKey.SourceCol
}
func edgeLine(edge *basetypes.Edge) int {
	if edge == nil || edge.Meta == nil {
		return edge.Line
	}
	value, ok := edge.Meta[basetypes.MetaCallLine]
	if !ok {
		return edge.Line
	}
	switch number := value.(type) {
	case int:
		if number != 0 {
			return number
		}
	case int64:
		if number != 0 {
			return int(number)
		}
	case float64:
		if number != 0 {
			return int(number)
		}
	}
	return edge.Line
}
