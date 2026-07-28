package testdata_indexer_test

import "github.com/winezer0/parser/basetypes"

type edgeQualitySummary struct {
	Language           string                  `json:"language"`
	Total              int                     `json:"total"`
	OriginScoreSources map[string]int          `json:"origin_score_sources"`
	OriginScoreBuckets map[string]int          `json:"origin_score_buckets"`
	Origins            map[string]int          `json:"origins"`
	Tiers              map[string]int          `json:"tiers"`
	RawZero            int                     `json:"raw_zero"`
	OriginScoreZero    int                     `json:"origin_score_zero"`
	WeakSamples        []edgeQualityWeakSample `json:"weak_samples,omitempty"`
}

type edgeQualityWeakSample struct {
	Kind              basetypes.EdgeKind `json:"kind"`
	SourceFile        string             `json:"source_file"`
	Line              int                `json:"line"`
	Origin            string             `json:"origin"`
	Tier              string             `json:"tier,omitempty"`
	From              string             `json:"from"`
	To                string             `json:"to"`
	ConfidenceRaw     float64            `json:"confidence_raw"`
	OriginScore       float64            `json:"origin_score"`
	OriginScoreSource string             `json:"origin_score_source"`
	OriginScoreBucket string             `json:"origin_score_bucket"`
}

// buildEdgeQualitySummary builds a resolved edge quality summary report.
func buildEdgeQualitySummary(lang string, edges []*basetypes.Edge) edgeQualitySummary {
	summary := edgeQualitySummary{
		Language:           lang,
		OriginScoreSources: map[string]int{},
		OriginScoreBuckets: map[string]int{},
		Origins:            map[string]int{},
		Tiers:              map[string]int{},
	}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		score, source := originDisplayScore(edge)
		summary.Total++
		summary.OriginScoreSources[source]++
		summary.OriginScoreBuckets[originScoreBucket(score)]++
		summary.Origins[edge.Origin]++
		summary.Tiers[edge.ResolutionTier()]++
		if edge.Confidence == 0 {
			summary.RawZero++
		}
		if score == 0 {
			summary.OriginScoreZero++
		}
		if isWeakOrigin(edge.Origin) && len(summary.WeakSamples) < 20 {
			summary.WeakSamples = append(summary.WeakSamples, buildWeakSample(edge, score, source))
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
func buildWeakSample(edge *basetypes.Edge, score float64, source string) edgeQualityWeakSample {
	return edgeQualityWeakSample{
		Kind:              edge.Kind,
		SourceFile:        edge.SourceFile,
		Line:              edge.Line,
		Origin:            edge.Origin,
		Tier:              edge.ResolutionTier(),
		From:              compactNodeID(edge.From),
		To:                compactNodeID(edge.To),
		ConfidenceRaw:     edge.Confidence,
		OriginScore:       score,
		OriginScoreSource: source,
		OriginScoreBucket: originScoreBucket(score),
	}
}
