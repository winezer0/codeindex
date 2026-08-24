package qualitybaseline

import (
	"fmt"
	"math"
	"sort"

	"github.com/winezer0/parser/basetypes"
)

// OriginLabel records whether an observed relation is supported by a labelled truth set.
type OriginLabel struct {
	ID               string `json:"id"`
	Language         string `json:"language"`
	EdgeKind         string `json:"edge_kind"`
	ResolverReason   string `json:"resolver_reason,omitempty"`
	Origin           string `json:"origin"`
	Expected         bool   `json:"expected"` // Exact target relation is expected.
	Observed         bool   `json:"observed"` // Exact target relation was resolved.
	BoundaryExpected bool   `json:"boundary_expected,omitempty"`
	BoundaryObserved bool   `json:"boundary_observed,omitempty"`
	Repository       string `json:"repository,omitempty"`
	Commit           string `json:"commit,omitempty"`
	SourceFile       string `json:"source_file,omitempty"`
	SourceLine       int    `json:"source_line,omitempty"`
	ExpectedTarget   string `json:"expected_target,omitempty"`
	ObservedTarget   string `json:"observed_target,omitempty"`
}

// CalibrationStats summarizes relation quality for one grouping dimension.
type CalibrationStats struct {
	Samples       int     `json:"samples"`
	Expected      int     `json:"expected"`
	Observed      int     `json:"observed"`
	TruePositive  int     `json:"true_positive"`
	FalsePositive int     `json:"false_positive"`
	FalseNegative int     `json:"false_negative"`
	Precision     float64 `json:"precision"`
	Recall        float64 `json:"recall"`
}

// OriginCalibrationBand summarizes labelled quality for one Origin.
type OriginCalibrationBand struct {
	Origin                   string  `json:"origin"`
	Score                    float64 `json:"score"`
	Expected                 int     `json:"expected"`
	Observed                 int     `json:"observed"`
	TruePositive             int     `json:"true_positive"`
	FalsePositive            int     `json:"false_positive"`
	FalseNegative            int     `json:"false_negative"`
	Precision                float64 `json:"precision"`
	Recall                   float64 `json:"recall"`
	ScoreGap                 float64 `json:"score_gap"`
	AbsoluteCalibrationError float64 `json:"absolute_calibration_error"`
	CalibrationError         float64 `json:"calibration_error"` // Deprecated signed alias for ScoreGap.
}

// OriginCalibration summarizes Origin quality without changing persisted scores.
type OriginCalibration struct {
	Samples               int                              `json:"samples"`
	Expected              int                              `json:"expected"`
	Observed              int                              `json:"observed"`
	TruePositive          int                              `json:"true_positive"`
	FalsePositive         int                              `json:"false_positive"`
	FalseNegative         int                              `json:"false_negative"`
	Precision             float64                          `json:"precision"`
	Recall                float64                          `json:"recall"`
	BoundaryExpected      int                              `json:"boundary_expected"`
	BoundaryObserved      int                              `json:"boundary_observed"`
	BoundaryTruePositive  int                              `json:"boundary_true_positive"`
	BoundaryFalsePositive int                              `json:"boundary_false_positive"`
	BoundaryFalseNegative int                              `json:"boundary_false_negative"`
	BoundaryPrecision     float64                          `json:"boundary_precision"`
	BoundaryRecall        float64                          `json:"boundary_recall"`
	ByOrigin              map[string]OriginCalibrationBand `json:"by_origin"`
	ByLanguage            map[string]CalibrationStats      `json:"by_language,omitempty"`
	ByEdgeKind            map[string]CalibrationStats      `json:"by_edge_kind,omitempty"`
	ByResolverReason      map[string]CalibrationStats      `json:"by_resolver_reason,omitempty"`
}

// EvaluateOriginCalibration computes precision and recall from labelled relations.
func EvaluateOriginCalibration(labels []OriginLabel) OriginCalibration {
	result := OriginCalibration{
		Samples:          len(labels),
		ByOrigin:         make(map[string]OriginCalibrationBand),
		ByLanguage:       make(map[string]CalibrationStats),
		ByEdgeKind:       make(map[string]CalibrationStats),
		ByResolverReason: make(map[string]CalibrationStats),
	}
	for _, label := range labels {
		updateStats(&result.Expected, &result.Observed, &result.TruePositive, &result.FalsePositive, &result.FalseNegative, label.Expected, label.Observed)
		updateStats(&result.BoundaryExpected, &result.BoundaryObserved, &result.BoundaryTruePositive, &result.BoundaryFalsePositive, &result.BoundaryFalseNegative, label.BoundaryExpected, label.BoundaryObserved)
		band := result.ByOrigin[label.Origin]
		band.Origin = label.Origin
		band.Score = basetypes.OriginScore(label.Origin)
		if label.Expected {
			band.Expected++
		}
		if label.Observed {
			band.Observed++
		}
		if label.Expected && label.Observed {
			band.TruePositive++
		} else if !label.Expected && label.Observed {
			band.FalsePositive++
		} else if label.Expected && !label.Observed {
			band.FalseNegative++
		}
		band.Precision = ratio(band.TruePositive, band.Observed)
		band.Recall = ratio(band.TruePositive, band.Expected)
		if band.Observed > 0 {
			band.ScoreGap = band.Precision - band.Score
			band.AbsoluteCalibrationError = math.Abs(band.ScoreGap)
			band.CalibrationError = band.ScoreGap
		}
		result.ByOrigin[label.Origin] = band
		updateDimension(result.ByLanguage, label.Language, label.Expected, label.Observed)
		updateDimension(result.ByEdgeKind, label.EdgeKind, label.Expected, label.Observed)
		updateDimension(result.ByResolverReason, resolverReasonKey(label.ResolverReason), label.Expected, label.Observed)
	}
	result.Precision = ratio(result.TruePositive, result.Observed)
	result.Recall = ratio(result.TruePositive, result.Expected)
	result.BoundaryPrecision = ratio(result.BoundaryTruePositive, result.BoundaryObserved)
	result.BoundaryRecall = ratio(result.BoundaryTruePositive, result.BoundaryExpected)
	return result
}

func updateStats(expected, observed, truePositive, falsePositive, falseNegative *int, want, got bool) {
	if want {
		(*expected)++
	}
	if got {
		(*observed)++
	}
	switch {
	case want && got:
		(*truePositive)++
	case !want && got:
		(*falsePositive)++
	case want && !got:
		(*falseNegative)++
	}
}

func updateDimension(dimensions map[string]CalibrationStats, key string, expected, observed bool) {
	stats := dimensions[key]
	stats.Samples++
	updateStats(&stats.Expected, &stats.Observed, &stats.TruePositive, &stats.FalsePositive, &stats.FalseNegative, expected, observed)
	stats.Precision = ratio(stats.TruePositive, stats.Observed)
	stats.Recall = ratio(stats.TruePositive, stats.Expected)
	dimensions[key] = stats
}

func resolverReasonKey(reason string) string {
	if reason == "" {
		return "unspecified"
	}
	return reason
}

// ValidateOriginCalibration checks that labelled data references known origins and preserves score ordering.
func ValidateOriginCalibration(calibration OriginCalibration) error {
	for origin, band := range calibration.ByOrigin {
		if !knownOrigin(origin) {
			return fmt.Errorf("unknown origin %q in calibration", origin)
		}
		if band.Score != basetypes.OriginScore(origin) {
			return fmt.Errorf("origin %q score %.3f does not match OriginScore %.3f", origin, band.Score, basetypes.OriginScore(origin))
		}
	}
	ordered := []string{
		basetypes.OriginLSPResolved,
		basetypes.OriginLSPDispatch,
		basetypes.OriginASTResolved,
		basetypes.OriginASTInferred,
		basetypes.OriginTextMatched,
		basetypes.OriginASTInferredFallback,
		basetypes.OriginSpeculative,
	}
	for index := 1; index < len(ordered); index++ {
		if basetypes.OriginScore(ordered[index-1]) <= basetypes.OriginScore(ordered[index]) {
			return fmt.Errorf("origin score ordering violated between %q and %q", ordered[index-1], ordered[index])
		}
	}
	return nil
}

func knownOrigin(origin string) bool {
	switch origin {
	case basetypes.OriginLSPResolved, basetypes.OriginLSPDispatch,
		basetypes.OriginASTResolved, basetypes.OriginASTInferred,
		basetypes.OriginASTInferredFallback, basetypes.OriginTextMatched,
		basetypes.OriginSpeculative, basetypes.OriginUnknown:
		return true
	default:
		return false
	}
}

// SortedOrigins returns calibration origins in deterministic score order.
func (calibration OriginCalibration) SortedOrigins() []string {
	origins := make([]string, 0, len(calibration.ByOrigin))
	for origin := range calibration.ByOrigin {
		origins = append(origins, origin)
	}
	sort.Slice(origins, func(left, right int) bool {
		return basetypes.OriginScore(origins[left]) > basetypes.OriginScore(origins[right])
	})
	return origins
}

func ratio(numerator, denominator int) float64 {
	if denominator == 0 {
		return 1
	}
	return float64(numerator) / float64(denominator)
}
