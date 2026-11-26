package plan

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/ruleengine/rule"

	"github.com/winezer0/parser/contenthash"
)

func normalizeModes(values []rule.RuleMode) ([]rule.RuleMode, error) {
	seen := make(map[rule.RuleMode]struct{}, len(values))
	for _, value := range values {
		if modeRank(value) < 0 {
			return nil, fmt.Errorf("scan plan: unsupported mode %q", value)
		}
		seen[value] = struct{}{}
	}
	if len(seen) == 0 {
		return nil, fmt.Errorf("scan plan: at least one mode is required")
	}
	result := make([]rule.RuleMode, 0, len(seen))
	for value := range seen {
		result = append(result, value)
	}
	sort.Slice(result, func(i, j int) bool { return modeRank(result[i]) < modeRank(result[j]) })
	return result, nil
}

func normalizeRules(values []rule.Rule, modes []rule.RuleMode) ([]PlannedRule, error) {
	selected := make(map[rule.RuleMode]bool, len(modes))
	for _, mode := range modes {
		selected[mode] = true
	}
	seen := make(map[string]struct{}, len(values))
	matched := make(map[rule.RuleMode]bool, len(modes))
	result := make([]PlannedRule, 0, len(values))
	for index := range values {
		current := values[index]
		if !selected[current.GetMode()] {
			continue
		}
		if err := current.Validate(); err != nil {
			return nil, fmt.Errorf("scan plan: rule %q: %w", current.Name, err)
		}
		id := strings.TrimSpace(current.ID)
		if id == "" {
			return nil, fmt.Errorf("scan plan: rule %q requires an ID", current.Name)
		}
		if _, exists := seen[id]; exists {
			return nil, fmt.Errorf("scan plan: duplicate rule id %q", id)
		}
		seen[id] = struct{}{}
		definitionDigest, err := ruleDigest(current)
		if err != nil {
			return nil, fmt.Errorf("scan plan: digest rule %q: %w", id, err)
		}
		mode := current.GetMode()
		suffixes, err := current.TextSuffixes()
		if err != nil {
			return nil, err
		}
		matched[mode] = true
		result = append(result, PlannedRule{
			ID: id, Mode: mode, Verify: current.Verify, Category: strings.TrimSpace(string(current.Category)),
			Languages: normalizedStrings(current.Languages), Suffixes: normalizedSuffixes(current.Suffixes), DefinitionDigest: definitionDigest,
			TextSuffixes: suffixes, RequiresFileReads: current.GetLocate() == rule.LocateCode,
		})
	}
	for _, mode := range modes {
		if !matched[mode] {
			return nil, fmt.Errorf("scan plan: selected mode %q has no valid rules", mode)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Mode != result[j].Mode {
			return modeRank(result[i].Mode) < modeRank(result[j].Mode)
		}
		if result[i].ID != result[j].ID {
			return result[i].ID < result[j].ID
		}
		return result[i].DefinitionDigest < result[j].DefinitionDigest
	})
	return result, nil
}

func normalizeTargets(root string, values []Target) ([]PlannedFile, error) {
	absoluteRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("scan plan: resolve source root: %w", err)
	}
	seen := make(map[string]struct{}, len(values))
	result := make([]PlannedFile, 0, len(values))
	for _, value := range values {
		path, err := normalizeTargetPath(value.Path)
		if err != nil {
			return nil, err
		}
		key := strings.ToLower(path)
		if _, exists := seen[key]; exists {
			return nil, fmt.Errorf("scan plan: duplicate target path %q", path)
		}
		seen[key] = struct{}{}
		content, err := readTarget(absoluteRoot, path)
		if err != nil {
			return nil, err
		}
		result = append(result, PlannedFile{
			Path: path, Language: strings.ToLower(strings.TrimSpace(value.Language)),
			ContentDigest: digestBytes(content),
		})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Path < result[j].Path })
	return result, nil
}

func normalizeTargetPath(value string) (string, error) {
	path := filepath.ToSlash(filepath.Clean(strings.TrimSpace(value)))
	path = strings.TrimPrefix(path, "./")
	if path == "" || path == "." || filepath.IsAbs(path) || strings.HasPrefix(path, "../") {
		return "", fmt.Errorf("scan plan: target path must be repository-relative: %q", value)
	}
	return path, nil
}

func readTarget(root string, relative string) ([]byte, error) {
	path := filepath.Join(root, filepath.FromSlash(relative))
	resolved, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("scan plan: resolve target %q: %w", relative, err)
	}
	contained, err := filepath.Rel(root, resolved)
	if err != nil || contained == ".." || strings.HasPrefix(contained, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("scan plan: target escapes source root: %q", relative)
	}
	content, err := os.ReadFile(resolved)
	if err != nil {
		return nil, fmt.Errorf("scan plan: read target %q: %w", relative, err)
	}
	return content, nil
}

func ruleDigest(value rule.Rule) (string, error) {
	value.Languages = normalizedStrings(value.Languages)
	value.Suffixes = normalizedSuffixes(value.Suffixes)
	value.Sources = normalizedStrings(value.Sources)
	value.Sinks = normalizedStrings(value.Sinks)
	if value.SourceFilters != nil {
		filters := *value.SourceFilters
		filters.Kinds = normalizedStrings(filters.Kinds)
		filters.Packages = normalizedStrings(filters.Packages)
		value.SourceFilters = &filters
	}
	if value.SinkFilters != nil {
		filters := *value.SinkFilters
		filters.Kinds = normalizedStrings(filters.Kinds)
		filters.Packages = normalizedStrings(filters.Packages)
		value.SinkFilters = &filters
	}
	value.Sanitizers = normalizedStrings(value.Sanitizers)
	value.Gadgets = normalizedStrings(value.Gadgets)
	if value.EdgeFilters != nil {
		filters := *value.EdgeFilters
		filters.Kinds = normalizedStrings(filters.Kinds)
		filters.Origins = normalizedStrings(filters.Origins)
		value.EdgeFilters = &filters
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return digestBytes(encoded), nil
}

func planDigest(value ScanPlan) (string, error) {
	value.Digest = ""
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return digestBytes(encoded), nil
}

func normalizedStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

// normalizedSuffixes canonicalizes suffix spelling for stable plan digests.
func normalizedSuffixes(values []string) []string {
	lower := make([]string, len(values))
	for index, value := range values {
		lower[index] = strings.ToLower(value)
	}
	return normalizedStrings(lower)
}

func digestBytes(value []byte) string {
	digest := contenthash.Sum256(value)
	return hex.EncodeToString(digest[:])
}

func modeRank(value rule.RuleMode) int {
	switch value {
	case rule.ModeCF:
		return 0
	case rule.ModeTF:
		return 1
	case rule.ModeNone:
		return 2
	default:
		return -1
	}
}
