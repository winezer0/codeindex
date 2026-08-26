package testdata_indexer_test

import "github.com/winezer0/parser/basetypes"

// edgeReport represents the observable edge fields in the test report.
type edgeReport struct {
	From            string                    `json:"from"`
	To              string                    `json:"to"`
	Kind            basetypes.EdgeKind        `json:"kind"`
	ModuleClass     basetypes.ModuleClass     `json:"target_module_class,omitempty"`
	ResolutionState basetypes.ResolutionState `json:"resolution_state,omitempty"`
	SourceFile      string                    `json:"source_file"`
	Line            int                       `json:"line"`
	ArgCount        *basetypes.ArityRange     `json:"arg_count,omitempty"`
	OriginScore     float64                   `json:"origin_score"`
	Origin          string                    `json:"origin,omitempty"`
	CrossRepo       bool                      `json:"cross_repo,omitempty"`
	Vias            []string                  `json:"vias,omitempty"`
	Alias           string                    `json:"alias,omitempty"`
	Meta            map[string]any            `json:"meta,omitempty"`
}

// edgeReports converts internal Edge to a report DTO with query-time derived confidence.
func edgeReports(edges []*basetypes.Edge) []edgeReport {
	out := make([]edgeReport, 0, len(edges))
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		score := originScore(edge)
		out = append(out, edgeReport{
			From:            edge.From,
			To:              edge.To,
			Kind:            edge.Kind,
			ModuleClass:     edge.TargetModuleClass,
			ResolutionState: edge.ResolutionState,
			SourceFile:      edge.SourceFile,
			Line:            edge.Line,
			ArgCount:        edge.ArgCount,
			OriginScore:     score,
			Origin:          edge.Origin,
			CrossRepo:       edge.CrossRepo,
			Vias:            append([]string(nil), edge.Vias...),
			Alias:           edge.Alias,
			Meta:            edge.Meta,
		})
	}
	return out
}

// originScore calculates the report score directly from the edge origin.
func originScore(edge *basetypes.Edge) float64 {
	if edge == nil {
		return 0
	}
	return basetypes.OriginScore(edge.Origin)
}
