package excludes

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/pkg/pathkey"
	gitignore "github.com/winezer0/goignore"
)

var testPathRules = mustCompileTestPathRules()

// IsTestPath reports whether a relative or absolute path matches TestPatterns.
func IsTestPath(value string) bool {
	for _, candidate := range testPathCandidates(value) {
		if testPathRulesMatch(candidate) {
			return true
		}
	}
	return false
}

func mustCompileTestPathRules() *gitignore.RuleSet {
	rules, err := compilePolicyRules(TestPatterns)
	if err != nil {
		panic(err)
	}
	return rules
}

func testPathRulesMatch(value string) bool {
	if value == "" || value == "." {
		return false
	}
	if matched, _ := testPathRules.MatchesPathHow(value, false); matched {
		return true
	}
	parts := strings.Split(value, "/")
	for end := len(parts) - 1; end > 0; end-- {
		if matched, _ := testPathRules.MatchesPathHow(strings.Join(parts[:end], "/"), true); matched {
			return true
		}
	}
	return false
}

func testPathCandidates(value string) []string {
	cleaned := filepath.Clean(value)
	slash := pathkey.Normalize(filepath.ToSlash(cleaned))
	if slash == "." || slash == "" {
		return nil
	}
	candidates := []string{slash}
	if volume := filepath.VolumeName(cleaned); volume != "" {
		withoutVolume := strings.TrimPrefix(slash, filepath.ToSlash(volume))
		candidates = append(candidates, strings.TrimPrefix(withoutVolume, "/"))
	}
	candidates = append(candidates, strings.TrimPrefix(slash, "/"))
	return uniqueTestPathCandidates(candidates)
}

func uniqueTestPathCandidates(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || value == "." {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}
