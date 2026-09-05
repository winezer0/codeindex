package main

import (
	"strings"

	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/parser/basetypes"
)

// edgeFilterOptions builds edge filter parameters for JSON output.
func edgeFilterOptions(args cliArgs) traverse.FilterOptions {
	confidence := querypolicy.ConfidenceFilter{Origins: splitCSV(args.origins)}
	if args.onlyPrecise {
		confidence.States = []querypolicy.ResolutionState{querypolicy.StateResolved}
		confidence.Origins = []string{
			basetypes.OriginLSPResolved,
			basetypes.OriginLSPDispatch,
			basetypes.OriginASTResolved,
		}
	}
	return traverse.FilterOptions{Confidence: confidence}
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
