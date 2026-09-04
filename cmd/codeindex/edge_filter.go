package main

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
)

// edgeFilterOptions builds edge filter parameters for JSON output.
func edgeFilterOptions(args cliArgs) graphquery.FilterOptions {
	confidence := graphquery.ConfidenceFilter{Origins: splitCSV(args.origins)}
	if args.onlyPrecise {
		confidence.States = []graphquery.ResolutionState{graphquery.StateResolved}
		confidence.Origins = []string{
			basetypes.OriginLSPResolved,
			basetypes.OriginLSPDispatch,
			basetypes.OriginASTResolved,
		}
	}
	return graphquery.FilterOptions{Confidence: confidence}
}

// splitCSV splits comma-separated command-line arguments.
func splitCSV(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}
