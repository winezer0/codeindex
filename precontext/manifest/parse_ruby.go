package manifest

import (
	"regexp"
	"sort"
	"strings"
)

var rubyGemPattern = regexp.MustCompile(`(?m)^\s*gem\s+["']([^"']+)["'](?:\s*,\s*["']([^"']+)["'])?`)

// ParseGemfile parses the common Gemfile dependency form. Group-specific
// development and test gems are marked indirect.
func ParseGemfile(source []byte) []Spec {
	result := make([]Spec, 0)
	for _, match := range rubyGemPattern.FindAllStringSubmatch(string(source), -1) {
		if len(match) != 3 || match[1] == "" {
			continue
		}
		line := match[0]
		indirect := strings.Contains(line, ":development") || strings.Contains(line, ":test")
		result = append(result, Spec{Ecosystem: "ruby", Path: match[1], Version: match[2], Indirect: indirect})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Path < result[j].Path })
	return result
}

// ParseGemfileName extracts a gemspec-style project name when present.
func ParseGemfileName(source []byte) string {
	pattern := regexp.MustCompile(`(?m)^\s*(?:spec\.)?name\s*=\s*["']([^"']+)["']`)
	match := pattern.FindStringSubmatch(string(source))
	if len(match) == 2 {
		return match[1]
	}
	return ""
}
