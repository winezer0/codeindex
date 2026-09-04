package manifest

import (
	"regexp"
	"sort"
)

var mixDependencyPattern = regexp.MustCompile(`\{\s*:([A-Za-z0-9_!?]+)\s*,\s*["']([^"']+)["']([^}]*)\}`)

// ParseMixExs parses Mix dependency tuples and marks dev/test-only entries
// indirect.
func ParseMixExs(source []byte) []Spec {
	result := make([]Spec, 0)
	for _, match := range mixDependencyPattern.FindAllStringSubmatch(string(source), -1) {
		if len(match) != 4 {
			continue
		}
		indirect := regexp.MustCompile(`only:\s*:(?:dev|test)|runtime:\s*false`).MatchString(match[3])
		result = append(result, Spec{Ecosystem: "elixir", Path: match[1], Version: match[2], Indirect: indirect})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Path < result[j].Path })
	return result
}

// ParseMixProjectName extracts the Mix application name.
func ParseMixProjectName(source []byte) string {
	pattern := regexp.MustCompile(`(?m)\bapp:\s*(?::([A-Za-z0-9_!?]+)|["']([^"']+)["'])`)
	match := pattern.FindStringSubmatch(string(source))
	if len(match) == 3 {
		if match[1] != "" {
			return match[1]
		}
		return match[2]
	}
	return ""
}
