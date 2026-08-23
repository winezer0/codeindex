package testdata_indexer_test

import "github.com/winezer0/parser/basetypes"

type edgeQualitySummary struct {
	Language           string                  `json:"language"`
	Total              int                     `json:"total"`
	OriginScoreBuckets map[string]int          `json:"origin_score_buckets"`
	Origins            map[string]int          `json:"origins"`
	OriginScoreZero    int                     `json:"origin_score_zero"`
	WeakSamples        []edgeQualityWeakSample `json:"weak_samples,omitempty"`
}

type edgeQualityWeakSample struct {
	Kind              basetypes.EdgeKind `json:"kind"`
	SourceFile        string             `json:"source_file"`
	Line              int                `json:"line"`
	Origin            string             `json:"origin"`
	From              string             `json:"from"`
	To                string             `json:"to"`
	OriginScore       float64            `json:"origin_score"`
	OriginScoreBucket string             `json:"origin_score_bucket"`
}

// buildEdgeQualitySummary builds a resolved edge quality summary report.
func buildEdgeQualitySummary(lang string, edges []*basetypes.Edge) edgeQualitySummary {
	summary := edgeQualitySummary{
		Language:           lang,
		OriginScoreBuckets: map[string]int{},
		Origins:            map[string]int{},
	}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		score := originScore(edge)
		summary.Total++
		summary.OriginScoreBuckets[originScoreBucket(score)]++
		summary.Origins[edge.Origin]++
		if score == 0 {
			summary.OriginScoreZero++
		}
		if isWeakOrigin(edge.Origin) && len(summary.WeakSamples) < 20 {
			summary.WeakSamples = append(summary.WeakSamples, buildWeakSample(edge, score))
		}
	}
	return summary
}

// originScoreBucket returns the origin score bucket for report display.
func originScoreBucket(score float64) string {
	switch {
	case score <= 0:
		return "zero"
	case score < 0.5:
		return "lt_0_5"
	case score < 0.8:
		return "lt_0_8"
	case score < 0.9:
		return "lt_0_9"
	default:
		return "gte_0_9"
	}
}

// buildWeakSample builds a weak-origin edge sample.
func buildWeakSample(edge *basetypes.Edge, score float64) edgeQualityWeakSample {
	return edgeQualityWeakSample{
		Kind:              edge.Kind,
		SourceFile:        edge.SourceFile,
		Line:              edge.Line,
		Origin:            edge.Origin,
		From:              compactNodeID(edge.From),
		To:                compactNodeID(edge.To),
		OriginScore:       score,
		OriginScoreBucket: originScoreBucket(score),
	}
}
