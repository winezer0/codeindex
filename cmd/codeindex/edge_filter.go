package main

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graphquery"
)

// edgeFilterOptions builds edge filter parameters for JSON output.
func edgeFilterOptions(args cliArgs) graphquery.FilterOptions {
	confidence := graphquery.ConfidenceFilter{MinConfidence: args.minConfidence, AllowedOrigins: splitCSV(args.origins)}
	if args.onlyPrecise {
		confidence.States = []graphquery.ResolutionState{graphquery.StateConfirmed}
	}
	return graphquery.FilterOptions{Confidence: confidence, IncludeSpeculative: args.includeSpeculative}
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
