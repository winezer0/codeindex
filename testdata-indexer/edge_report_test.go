package testdata_indexer_test

import "github.com/winezer0/parser/basetypes"

const (
	scoreSourceRaw         = "raw"
	scoreSourceOrigin      = "origin_derived"
	scoreSourceKindDefault = "kind_default"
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
	OriginScore     float64            `json:"origin_score"`
	OriginScoreSrc  string             `json:"origin_score_source"`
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
		score, source := originDisplayScore(edge)
		out = append(out, edgeReport{
			From:            edge.From,
			To:              edge.To,
			Kind:            edge.Kind,
			Source:          edge.Source,
			SourceFile:      edge.SourceFile,
			Line:            edge.Line,
			ArgCount:        edge.ArgCount,
			Confidence:      edge.Confidence,
			ConfidenceRaw:   edge.Confidence,
			OriginScore:     score,
			OriginScoreSrc:  source,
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

// originDisplayScore 计算报告展示用来源分值和来源。
func originDisplayScore(edge *basetypes.Edge) (float64, string) {
	if edge == nil {
		return 0, scoreSourceKindDefault
	}
	if edge.Confidence > 0 {
		return edge.Confidence, scoreSourceRaw
	}
	if edge.Origin != "" {
		return basetypes.EdgeTierScore(edge.Origin, edge.Kind), scoreSourceOrigin
	}
	return basetypes.EdgeTierScore("", edge.Kind), scoreSourceKindDefault
}
