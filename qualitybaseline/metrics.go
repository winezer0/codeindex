// Package qualitybaseline provides deterministic quality measurements for graph resolution.
package qualitybaseline

import (
	"sort"

	"github.com/winezer0/codeindex/graph/graphquery"
)

// AnalysisMode identifies whether optional semantic enrichment participated in a baseline run.
type AnalysisMode string

const (
	// SemanticDisabled measures the syntax and resolver-only pipeline.
	SemanticDisabled AnalysisMode = "semantic_disabled"
	// SemanticEnabled measures the same fixture with semantic enrichment enabled.
	SemanticEnabled AnalysisMode = "semantic_enabled"
)

// Expectations defines the exact relation and source-to-sink identities a fixture requires.
type Expectations struct {
	ConfirmedRelations []string
	PotentialRelations []string
	SourceSinkPaths    []string
}

// Observation contains the identities emitted by one analysis run.
type Observation struct {
	ConfirmedRelations []string
	PotentialRelations []string
	SourceSinkPaths    []string
}

// Ratio records an exact-match precision and recall pair with their counts.
type Ratio struct {
	Expected  int
	Observed  int
	Matched   int
	Precision float64
	Recall    float64
}

// Metrics summarizes one quality baseline without persisting scores into graph entities.
type Metrics struct {
	Mode                  AnalysisMode
	Confirmed             Ratio
	ConfirmedAndPotential Ratio
	SourceSink            Ratio
}

// CandidateStats summarizes unresolved boundaries and bounded candidate traversal work.
type CandidateStats struct {
	Boundaries        int
	Candidates        int
	MaxCandidates     int
	CandidateBranches int
	VisitedStates     int
	TraversedEdges    int
	UnresolvedEdges   int
	TruncationReasons []string
}

// Evaluate compares deterministic identities for one semantic mode.
func Evaluate(mode AnalysisMode, expected Expectations, observed Observation) Metrics {
	return Metrics{
		Mode:                  mode,
		Confirmed:             compare(expected.ConfirmedRelations, observed.ConfirmedRelations),
		ConfirmedAndPotential: compare(join(expected.ConfirmedRelations, expected.PotentialRelations), join(observed.ConfirmedRelations, observed.PotentialRelations)),
		SourceSink:            compare(expected.SourceSinkPaths, observed.SourceSinkPaths),
	}
}

// SummarizeCandidates derives query-work and candidate-distribution measurements.
func SummarizeCandidates(result graphquery.CallPathResult) CandidateStats {
	stats := CandidateStats{
		Boundaries:        len(result.PotentialPaths),
		CandidateBranches: result.Stats.CandidateBranches,
		VisitedStates:     result.Stats.VisitedStates,
		TraversedEdges:    result.Stats.TraversedEdges,
		UnresolvedEdges:   result.Stats.UnresolvedEdges,
		TruncationReasons: append([]string(nil), result.Stats.TruncationReasons...),
	}
	for _, path := range result.PotentialPaths {
		count := len(path.CandidateEvidence)
		stats.Candidates += count
		if count > stats.MaxCandidates {
			stats.MaxCandidates = count
		}
	}
	sort.Strings(stats.TruncationReasons)
	return stats
}

func compare(expected, observed []string) Ratio {
	expectedSet := stringSet(expected)
	observedSet := stringSet(observed)
	matched := 0
	for identity := range expectedSet {
		if _, ok := observedSet[identity]; ok {
			matched++
		}
	}
	return Ratio{
		Expected:  len(expectedSet),
		Observed:  len(observedSet),
		Matched:   matched,
		Precision: fraction(matched, len(observedSet)),
		Recall:    fraction(matched, len(expectedSet)),
	}
}

func join(left, right []string) []string {
	result := make([]string, 0, len(left)+len(right))
	result = append(result, left...)
	return append(result, right...)
}

func stringSet(values []string) map[string]struct{} {
	result := make(map[string]struct{}, len(values))
	for _, value := range values {
		if value != "" {
			result[value] = struct{}{}
		}
	}
	return result
}

func fraction(numerator, denominator int) float64 {
	if denominator == 0 {
		return 1
	}
	return float64(numerator) / float64(denominator)
}
