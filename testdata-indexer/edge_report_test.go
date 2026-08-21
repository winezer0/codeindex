package testdata_indexer_test

import "github.com/winezer0/parser/basetypes"

const (
	scoreSourceRaw         = "raw"
	scoreSourceOrigin      = "origin_derived"
	scoreSourceKindDefault = "kind_default"
)

// edgeReport represents the observable edge fields in the test report.
type edgeReport struct {
	From            string                `json:"from"`
	To              string                `json:"to"`
	Kind            basetypes.EdgeKind    `json:"kind"`
	Source          string                `json:"source,omitempty"`
	SourceFile      string                `json:"source_file"`
	Line            int                   `json:"line"`
	ArgCount        *basetypes.ArityRange `json:"arg_count,omitempty"`
	Confidence      float64               `json:"confidence"`
	ConfidenceRaw   float64               `json:"confidence_raw"`
	OriginScore     float64               `json:"origin_score"`
	OriginScoreSrc  string                `json:"origin_score_source"`
	ConfidenceLabel string                `json:"confidence_label,omitempty"`
	Origin          string                `json:"origin,omitempty"`
	Tier            string                `json:"tier,omitempty"`
	CrossRepo       bool                  `json:"cross_repo,omitempty"`
	Vias            []string              `json:"vias,omitempty"`
	Alias           string                `json:"alias,omitempty"`
	Meta            map[string]any        `json:"meta,omitempty"`
}

// edgeReports converts internal Edge to report DTO, preserving confidence fields hidden in the official JSON.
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
			ConfidenceLabel: basetypes.ConfidenceLabelFor(edge.Kind, edge.Confidence),
			Origin:          edge.Origin,
			Tier:            edge.ResolutionTier(),
			CrossRepo:       edge.CrossRepo,
			Vias:            append([]string(nil), edge.Vias...),
			Alias:           edge.Alias,
			Meta:            edge.Meta,
		})
	}
	return out
}

// originDisplayScore calculates the origin score and source for report display.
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
