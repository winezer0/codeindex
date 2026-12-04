package quality

import (
	"context"
	"fmt"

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
	SpeculativeRelations  int
	MetadataViolations    int
	ByOrigin              map[string]int
	ByConfidenceBand      map[string]int
	ByResolverReason      map[string]int
}

// QualityThresholds defines optional quality gates for one resolution report.
type QualityThresholds struct {
	Enabled                  bool
	MinResolutionRate        float64
	MaxSpeculativeRate       float64
	MaxMetadataViolationRate float64
}

// ResolutionRate returns the proportion of non-unresolved relations.
func (report ResolutionReport) ResolutionRate() float64 {
	if report.TotalRelations == 0 {
		return 1
	}
	return float64(report.ResolvedRelations) / float64(report.TotalRelations)
}

// SpeculativeRate returns the share of non-import relations marked speculative.
func (report ResolutionReport) SpeculativeRate() float64 {
	return report.rate(report.SpeculativeRelations, report.TotalRelations)
}

// MetadataViolationRate returns the share of relations missing required low-confidence metadata.
func (report ResolutionReport) MetadataViolationRate() float64 {
	return report.rate(report.MetadataViolations, report.TotalRelations)
}

// LowConfidenceResolvedRate returns the share of resolved relations below the low-confidence threshold.
func (report ResolutionReport) LowConfidenceResolvedRate() float64 {
	return report.rate(report.LowConfidenceResolved, report.ResolvedRelations)
}

// ValidateQuality checks report rates against configured monitoring thresholds.
func (report ResolutionReport) ValidateQuality(thresholds QualityThresholds) error {
	if !thresholds.Enabled {
		return nil
	}
	if thresholds.MinResolutionRate < 0 || thresholds.MinResolutionRate > 1 || thresholds.MaxSpeculativeRate < 0 || thresholds.MaxSpeculativeRate > 1 || thresholds.MaxMetadataViolationRate < 0 || thresholds.MaxMetadataViolationRate > 1 {
		return fmt.Errorf("quality thresholds must be between 0 and 1")
	}
	if report.ResolutionRate() < thresholds.MinResolutionRate {
		return fmt.Errorf("resolution rate %.3f is below minimum %.3f", report.ResolutionRate(), thresholds.MinResolutionRate)
	}
	if report.SpeculativeRate() > thresholds.MaxSpeculativeRate {
		return fmt.Errorf("speculative rate %.3f exceeds maximum %.3f", report.SpeculativeRate(), thresholds.MaxSpeculativeRate)
	}
	if report.MetadataViolationRate() > thresholds.MaxMetadataViolationRate {
		return fmt.Errorf("metadata violation rate %.3f exceeds maximum %.3f", report.MetadataViolationRate(), thresholds.MaxMetadataViolationRate)
	}
	return nil
}
func (report ResolutionReport) rate(numerator, denominator int) float64 {
	if denominator == 0 {
		return 0
	}
	return float64(numerator) / float64(denominator)
}

// Merge combines another report for multi-repository indexing aggregation.
func (report *ResolutionReport) Merge(other ResolutionReport) {
	if report.ByOrigin == nil {
		report.ByOrigin = make(map[string]int)
	}
	if report.ByConfidenceBand == nil {
		report.ByConfidenceBand = make(map[string]int)
	}
	if report.ByResolverReason == nil {
		report.ByResolverReason = make(map[string]int)
	}
	report.TotalRelations += other.TotalRelations
	report.ResolvedRelations += other.ResolvedRelations
	report.UnresolvedRelations += other.UnresolvedRelations
	report.ExternalRelations += other.ExternalRelations
	report.LowConfidenceResolved += other.LowConfidenceResolved
	report.SpeculativeRelations += other.SpeculativeRelations
	report.MetadataViolations += other.MetadataViolations
	mergeCounts(report.ByOrigin, other.ByOrigin)
	mergeCounts(report.ByConfidenceBand, other.ByConfidenceBand)
	mergeCounts(report.ByResolverReason, other.ByResolverReason)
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
		ByResolverReason: make(map[string]int),
	}
	if graph == nil {
		return report, nil
	}
	visit := func(edge *basetypes.Edge) error {
		if edge == nil || edge.Kind == basetypes.EdgeDependsOnModule {
			return nil
		}
		report.addEdge(edge)
		return nil
	}
	if streamer, ok := graph.(graph_store.ContextEdgeProjectionStreamer); ok {
		if err := streamer.StreamResolutionReportEdgesContext(ctx, visit); err != nil {
			return ResolutionReport{
				ByOrigin: make(map[string]int), ByConfidenceBand: make(map[string]int), ByResolverReason: make(map[string]int),
			}, err
		}
		return report, nil
	}
	edges, err := graph_store.ReadAllEdgesStrict(ctx, graph)
	if err != nil {
		return report, err
	}
	for _, edge := range edges {
		if err := visit(edge); err != nil {
			return report, err
		}
	}
	return report, nil
}

// addEdge counts a single non-import relation into the report.
func (report *ResolutionReport) addEdge(edge *basetypes.Edge) {
	report.TotalRelations++
	report.ByOrigin[edge.Origin]++
	report.ByConfidenceBand[confidenceBand(basetypes.OriginScore(edge.Origin))]++
	if reason := metadataString(edge, basetypes.MetaResolverReason); reason != "" {
		report.ByResolverReason[reason]++
	}
	if isSpeculativeEdge(edge) {
		report.SpeculativeRelations++
	}
	if isLowConfidenceMetadataViolation(edge) {
		report.MetadataViolations++
	}
	if basetypes.IsExternalEdge(edge) {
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
func metadataString(edge *basetypes.Edge, key string) string {
	if edge == nil || edge.Meta == nil {
		return ""
	}
	value, ok := edge.Meta[key].(string)
	if !ok {
		return ""
	}
	return value
}
func isSpeculativeEdge(edge *basetypes.Edge) bool {
	return edge != nil && edge.Origin == basetypes.OriginSpeculative
}
func isLowConfidenceMetadataViolation(edge *basetypes.Edge) bool {
	if edge == nil {
		return false
	}
	score := basetypes.OriginScore(edge.Origin)
	if score <= 0 || score > basetypes.OriginScore(basetypes.OriginTextMatched) {
		return false
	}
	return metadataString(edge, basetypes.MetaResolverReason) == ""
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
