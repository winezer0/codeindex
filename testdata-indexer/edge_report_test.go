package testdata_indexer_test

import "github.com/winezer0/parser/basetypes"

const (
	confidenceSourceRaw         = "raw"
	confidenceSourceOrigin      = "origin_derived"
	confidenceSourceKindDefault = "kind_default"
)

// edgeReport 表示测试报告中可观察的边字段。
type edgeReport struct {
	From            string             `json:"from"`
	To              string             `json:"to"`
	Kind            basetypes.EdgeKind `json:"kind"`
	Source          string             `json:"source,omitempty"`
	SourceFile      string             `json:"source_file"`
	Line            int                `json:"line"`
	ArgCount        *int               `json:"arg_count,omitempty"`
	Confidence      float64            `json:"confidence"`
	ConfidenceRaw   float64            `json:"confidence_raw"`
	ConfidenceScore float64            `json:"confidence_effective"`
	ConfidenceSrc   string             `json:"confidence_source"`
	ConfidenceLabel string             `json:"confidence_label,omitempty"`
	Origin          string             `json:"origin,omitempty"`
	Tier            string             `json:"tier,omitempty"`
	CrossRepo       bool               `json:"cross_repo,omitempty"`
	Via             string             `json:"via,omitempty"`
	Alias           string             `json:"alias,omitempty"`
	Meta            map[string]any     `json:"meta,omitempty"`
}

// edgeReports 将内部 Edge 转换为报告 DTO，保留正式 JSON 中隐藏的置信度字段。
func edgeReports(edges []*basetypes.Edge) []edgeReport {
	out := make([]edgeReport, 0, len(edges))
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		score, source := effectiveConfidence(edge)
		out = append(out, edgeReport{
			From:            edge.From,
			To:              edge.To,
			Kind:            edge.Kind,
			Source:          edge.Source,
			SourceFile:      edge.SourceFile,
			Line:            edge.Line,
			ArgCount:        edge.ArgCount,
			Confidence:      score,
			ConfidenceRaw:   edge.Confidence,
			ConfidenceScore: score,
			ConfidenceSrc:   source,
			ConfidenceLabel: edge.ConfidenceLabel,
			Origin:          edge.Origin,
			Tier:            edge.Tier,
			CrossRepo:       edge.CrossRepo,
			Via:             edge.Via,
			Alias:           edge.Alias,
			Meta:            edge.Meta,
		})
	}
	return out
}

// effectiveConfidence 计算报告展示用置信度和来源。
func effectiveConfidence(edge *basetypes.Edge) (float64, string) {
	if edge == nil {
		return 0, confidenceSourceKindDefault
	}
	if edge.Confidence > 0 {
		return edge.Confidence, confidenceSourceRaw
	}
	if edge.Origin != "" {
		return basetypes.EdgeTierScore(edge.Origin, edge.Kind), confidenceSourceOrigin
	}
	return basetypes.EdgeTierScore("", edge.Kind), confidenceSourceKindDefault
}
