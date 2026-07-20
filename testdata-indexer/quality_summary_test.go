package testdata_indexer_test

import "github.com/winezer0/parser/basetypes"

type edgeQualitySummary struct {
	Language          string                  `json:"language"`
	Total             int                     `json:"total"`
	ConfidenceSources map[string]int          `json:"confidence_sources"`
	ConfidenceBuckets map[string]int          `json:"confidence_buckets"`
	Origins           map[string]int          `json:"origins"`
	Tiers             map[string]int          `json:"tiers"`
	RawZero           int                     `json:"raw_zero"`
	EffectiveZero     int                     `json:"effective_zero"`
	WeakSamples       []edgeQualityWeakSample `json:"weak_samples,omitempty"`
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
	Confidence        float64            `json:"confidence_effective"`
	ConfidenceSource  string             `json:"confidence_source"`
	ConfidenceDisplay string             `json:"confidence_display"`
}

// buildEdgeQualitySummary 构建 resolved edge 质量摘要报告。
func buildEdgeQualitySummary(lang string, edges []*basetypes.Edge) edgeQualitySummary {
	summary := edgeQualitySummary{
		Language:          lang,
		ConfidenceSources: map[string]int{},
		ConfidenceBuckets: map[string]int{},
		Origins:           map[string]int{},
		Tiers:             map[string]int{},
	}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		score, source := effectiveConfidence(edge)
		summary.Total++
		summary.ConfidenceSources[source]++
		summary.ConfidenceBuckets[confidenceBucket(score)]++
		summary.Origins[edge.Origin]++
		summary.Tiers[edge.Tier]++
		if edge.Confidence == 0 {
			summary.RawZero++
		}
		if score == 0 {
			summary.EffectiveZero++
		}
		if isWeakOrigin(edge.Origin) && len(summary.WeakSamples) < 20 {
			summary.WeakSamples = append(summary.WeakSamples, buildWeakSample(edge, score, source))
		}
	}
	return summary
}

// confidenceBucket 返回报告展示置信度分桶。
func confidenceBucket(score float64) string {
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

// buildWeakSample 构建弱来源边样例。
func buildWeakSample(edge *basetypes.Edge, score float64, source string) edgeQualityWeakSample {
	return edgeQualityWeakSample{
		Kind:              edge.Kind,
		SourceFile:        edge.SourceFile,
		Line:              edge.Line,
		Origin:            edge.Origin,
		Tier:              edge.Tier,
		From:              compactNodeID(edge.From),
		To:                compactNodeID(edge.To),
		ConfidenceRaw:     edge.Confidence,
		Confidence:        score,
		ConfidenceSource:  source,
		ConfidenceDisplay: confidenceBucket(score),
	}
}
