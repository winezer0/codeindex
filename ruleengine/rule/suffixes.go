package rule

import (
	"fmt"
	"sort"
	"strings"

	"github.com/winezer0/parser/langmeta/detect"
)

// TextSuffixes returns the union of language and explicit suffixes.
// An empty result means that all readable text files are eligible.
func (r *Rule) TextSuffixes() ([]string, error) {
	if r == nil {
		return nil, fmt.Errorf("rule: rule is required")
	}
	seen := make(map[string]struct{})
	for _, language := range r.Languages {
		extensions := detect.Extensions(language)
		if strings.TrimSpace(language) == "" || len(extensions) == 0 {
			return nil, fmt.Errorf("rule: unsupported language %q", language)
		}
		for _, extension := range extensions {
			seen[strings.ToLower(extension)] = struct{}{}
		}
	}
	for _, value := range r.Suffixes {
		suffix := strings.ToLower(strings.TrimSpace(value))
		if !strings.HasPrefix(suffix, ".") || suffix == "." || strings.ContainsAny(suffix, `/\*?`) {
			return nil, fmt.Errorf("rule: invalid suffixes value %q", value)
		}
		seen[suffix] = struct{}{}
	}
	result := make([]string, 0, len(seen))
	for suffix := range seen {
		result = append(result, suffix)
	}
	sort.Strings(result)
	return result, nil
}
