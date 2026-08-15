package main

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graphquery"
)

// edgeFilterOptions builds edge filter parameters for JSON output.
func edgeFilterOptions(args cliArgs) graphquery.FilterOptions {
	return graphquery.FilterOptions{
		MinConfidence:      args.minConfidence,
		IncludeSpeculative: args.includeSpeculative,
		OnlyPrecise:        args.onlyPrecise,
		Origins:            splitCSV(args.origins),
		Tiers:              splitCSV(args.tiers),
	}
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
