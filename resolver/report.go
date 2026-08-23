package resolver

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
)

const (
	confidenceBandHigh   = "high"
	confidenceBandMedium = "medium"
	confidenceBandLow    = "low"
	confidenceBandUnset  = "unset"
)

// ResolutionReport aggregates resolver result quality signals; does not equate resolved count with semantic accuracy.
type ResolutionReport struct {
	TotalRelations        int
	ResolvedRelations     int
	UnresolvedRelations   int
	ExternalRelations     int
	LowConfidenceResolved int
	ByOrigin              map[string]int
	ByConfidenceBand      map[string]int
}

// ResolutionRate returns the proportion of non-unresolved relations.
func (report ResolutionReport) ResolutionRate() float64 {
	if report.TotalRelations == 0 {
		return 1
	}
	return float64(report.ResolvedRelations) / float64(report.TotalRelations)
}

// Merge combines another report for multi-repository indexing aggregation.
func (report *ResolutionReport) Merge(other ResolutionReport) {
	if report.ByOrigin == nil {
		report.ByOrigin = make(map[string]int)
	}
	if report.ByConfidenceBand == nil {
		report.ByConfidenceBand = make(map[string]int)
	}
	report.TotalRelations += other.TotalRelations
	report.ResolvedRelations += other.ResolvedRelations
	report.UnresolvedRelations += other.UnresolvedRelations
	report.ExternalRelations += other.ExternalRelations
	report.LowConfidenceResolved += other.LowConfidenceResolved
	mergeCounts(report.ByOrigin, other.ByOrigin)
	mergeCounts(report.ByConfidenceBand, other.ByConfidenceBand)
}

// mergeCounts merges string count maps.
func mergeCounts(target, source map[string]int) {
	for key, count := range source {
		target[key] += count
	}
}

// BuildResolutionReport aggregates resolution status and confidence distribution based on structured edge fields.
func BuildResolutionReport(ctx context.Context, graph graph_store.ContextReader) (ResolutionReport, error) {
	report := ResolutionReport{
		ByOrigin:         make(map[string]int),
		ByConfidenceBand: make(map[string]int),
	}
	if graph == nil {
		return report, nil
	}
	edges, err := graph_store.ReadAllEdgesStrict(ctx, graph)
	if err != nil {
		return report, err
	}
	for _, edge := range edges {
		if edge == nil || edge.Kind == basetypes.EdgeImports {
			continue
		}
		report.addEdge(edge)
	}
	return report, nil
}

// addEdge counts a single non-import relation into the report.
func (report *ResolutionReport) addEdge(edge *basetypes.Edge) {
	report.TotalRelations++
	report.ByOrigin[edge.Origin]++
	report.ByConfidenceBand[confidenceBand(basetypes.OriginScore(edge.Origin))]++
	if basetypes.IsExternalSource(edge.Source) {
		report.ExternalRelations++
	}
	if isUnresolvedRelation(edge) {
		report.UnresolvedRelations++
		return
	}
	report.ResolvedRelations++
	if score := basetypes.OriginScore(edge.Origin); score > 0 && score <= basetypes.OriginScore(basetypes.OriginTextMatched) {
		report.LowConfidenceResolved++
	}
}

// isUnresolvedRelation checks whether the relation target is still a resolver placeholder.
func isUnresolvedRelation(edge *basetypes.Edge) bool {
	return repoutils.IsUnresolvedTarget(edge.To)
}

// confidenceBand maps confidence to a unified tier.
func confidenceBand(confidence float64) string {
	switch {
	case confidence >= basetypes.OriginScore(basetypes.OriginASTResolved):
		return confidenceBandHigh
	case confidence >= basetypes.OriginScore(basetypes.OriginASTInferred):
		return confidenceBandMedium
	case confidence > 0:
		return confidenceBandLow
	default:
		return confidenceBandUnset
	}
}
