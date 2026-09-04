package workspace

import "strings"

// parseYAMLFlowSequence parses a single-line YAML flow sequence (e.g. ["a/*", 'b/*'])
// and extracts the string items within. It only handles the flat single-level
// string list structure used by pnpm workspace configuration.
func parseYAMLFlowSequence(s string) []string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "[")
	s = strings.TrimSuffix(s, "]")
	if s == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(s, ",") {
		item := unquoteYAMLScalar(strings.TrimSpace(part))
		if item != "" {
			out = append(out, item)
		}
	}
	return out
}
