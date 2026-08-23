package testdata_indexer_test

import "github.com/winezer0/parser/basetypes"

const (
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

// edgeReports converts internal Edge to a report DTO with query-time derived confidence.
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
			Confidence:      score,
			OriginScore:     score,
			OriginScoreSrc:  source,
			ConfidenceLabel: basetypes.ConfidenceLabelFor(edge.Kind, score),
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
	if edge.Origin != "" {
		return basetypes.OriginScore(edge.Origin, edge.Kind), scoreSourceOrigin
	}
	return basetypes.OriginScore("", edge.Kind), scoreSourceKindDefault
}
