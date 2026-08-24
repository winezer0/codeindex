package qualitybaseline

import (
	"fmt"
	"sort"

	"github.com/winezer0/parser/basetypes"
)

// OriginLabel records whether an observed relation is supported by a labelled truth set.
type OriginLabel struct {
	Origin   string
	Expected bool
	Observed bool
}

// OriginCalibrationBand summarizes labelled quality for one Origin.
type OriginCalibrationBand struct {
	Origin           string  `json:"origin"`
	Score            float64 `json:"score"`
	Expected         int     `json:"expected"`
	Observed         int     `json:"observed"`
	TruePositive     int     `json:"true_positive"`
	FalsePositive    int     `json:"false_positive"`
	FalseNegative    int     `json:"false_negative"`
	Precision        float64 `json:"precision"`
	Recall           float64 `json:"recall"`
	CalibrationError float64 `json:"calibration_error"`
}

// OriginCalibration summarizes Origin quality without changing persisted scores.
type OriginCalibration struct {
	Samples       int                              `json:"samples"`
	Expected      int                              `json:"expected"`
	Observed      int                              `json:"observed"`
	TruePositive  int                              `json:"true_positive"`
	FalsePositive int                              `json:"false_positive"`
	FalseNegative int                              `json:"false_negative"`
	Precision     float64                          `json:"precision"`
	Recall        float64                          `json:"recall"`
	ByOrigin      map[string]OriginCalibrationBand `json:"by_origin"`
}

// EvaluateOriginCalibration computes precision and recall from labelled relations.
func EvaluateOriginCalibration(labels []OriginLabel) OriginCalibration {
	result := OriginCalibration{Samples: len(labels), ByOrigin: make(map[string]OriginCalibrationBand)}
	for _, label := range labels {
		if label.Expected {
			result.Expected++
		}
		if label.Observed {
			result.Observed++
		}
		if label.Expected && label.Observed {
			result.TruePositive++
		} else if !label.Expected && label.Observed {
			result.FalsePositive++
		} else if label.Expected && !label.Observed {
			result.FalseNegative++
		}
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
			band.CalibrationError = band.Precision - band.Score
		}
		result.ByOrigin[label.Origin] = band
	}
	result.Precision = ratio(result.TruePositive, result.Observed)
	result.Recall = ratio(result.TruePositive, result.Expected)
	return result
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
