package plan

import (
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/ruleengine/rule"
)

const (
	// SelectionPolicyVersion invalidates recovery when applicability semantics change.
	SelectionPolicyVersion = "suffix-selection/v1"
	// NoApplicableRules identifies successful selection without executable rules.
	NoApplicableRules        = "no_applicable_rules"
	invalidSelectionMessage  = "scan plan: invalid selection or plan digest"
	candidateMismatchMessage = "scan plan: candidate rules differ from the frozen selection"
)

// SelectionSummary binds candidate definitions, selectors and source scope to one selection.
type SelectionSummary struct {
	PolicyVersion   string          `json:"policy_version"`
	CandidateDigest string          `json:"candidate_digest"`
	FilesDigest     string          `json:"files_digest"`
	SelectedDigest  string          `json:"selected_digest"`
	CandidateCount  int             `json:"candidate_count"`
	SelectedCount   int             `json:"selected_count"`
	ExcludedCount   int             `json:"excluded_count"`
	Modes           []rule.RuleMode `json:"modes"`
	RuleIDs         []string        `json:"rule_ids"`
	Digest          string          `json:"digest"`
}

// RuleIdentity describes the exact work expected from one applicable rule.
type RuleIdentity struct {
	ID                string `json:"id"`
	DefinitionDigest  string `json:"definition_digest"`
	EligibleFiles     int    `json:"eligible_files"`
	RequiresFileReads bool   `json:"requires_file_reads"`
}

// selectRules indexes relevant filename suffixes once and shares identical rule scopes.
func selectRules(candidates []PlannedRule, files []PlannedFile, modes []rule.RuleMode, ids []string) ([]PlannedRule, [][]int, SelectionSummary) {
	requested := make(map[string]bool)
	for _, current := range candidates {
		for _, suffix := range current.TextSuffixes {
			requested[suffix] = true
		}
	}
	index := suffixIndex(files, requested)
	selected := make([]PlannedRule, 0)
	sets := make([][]int, 0)
	cache := make(map[string]int)
	for _, current := range candidates {
		key := strings.Join(current.TextSuffixes, "\x00")
		set, exists := cache[key]
		if !exists {
			matches := matchingIndexes(files, index, current.TextSuffixes)
			set = -1
			if len(matches) > 0 {
				set = len(sets)
				sets = append(sets, matches)
			}
			cache[key] = set
		}
		if set >= 0 {
			current.FileSet = set
			selected = append(selected, current)
		}
	}
	summary := SelectionSummary{
		PolicyVersion: SelectionPolicyVersion, CandidateCount: len(candidates), SelectedCount: len(selected),
		ExcludedCount: len(candidates) - len(selected), FilesDigest: valueDigest(files),
		Modes: append([]rule.RuleMode{}, modes...), RuleIDs: normalizedStrings(ids),
	}
	summary.CandidateDigest = CandidateDigest(candidates, summary.Modes, summary.RuleIDs)
	value := ScanPlan{Rules: selected, FileSets: sets}
	summary.SelectedDigest = valueDigest(value.ExpectedRules())
	summary.Digest = summaryDigest(summary)
	return selected, sets, summary
}

// suffixIndex indexes every requested dotted suffix, including compound extensions.
func suffixIndex(files []PlannedFile, requested map[string]bool) map[string][]int {
	index := make(map[string][]int, len(requested))
	for i, file := range files {
		name := strings.ToLower(path.Base(strings.ReplaceAll(file.Path, "\\", "/")))
		for offset := strings.IndexByte(name, '.'); offset >= 0; offset = strings.IndexByte(name, '.') {
			name = name[offset:]
			if requested[name] {
				index[name] = append(index[name], i)
			}
			name = name[1:]
		}
	}
	return index
}

// matchingIndexes unions indexed suffix matches in frozen file order.
func matchingIndexes(files []PlannedFile, index map[string][]int, suffixes []string) []int {
	if len(suffixes) == 0 {
		all := make([]int, len(files))
		for i := range all {
			all[i] = i
		}
		return all
	}
	seen := make(map[int]bool)
	for _, suffix := range suffixes {
		for _, i := range index[suffix] {
			seen[i] = true
		}
	}
	result := make([]int, 0, len(seen))
	for i := range seen {
		result = append(result, i)
	}
	sort.Ints(result)
	return result
}

// ExpectedRules returns identities without expanding shared file sets.
func (value *ScanPlan) ExpectedRules() []RuleIdentity {
	result := make([]RuleIdentity, 0, len(value.Rules))
	for _, current := range value.Rules {
		count := 0
		if current.FileSet >= 0 && current.FileSet < len(value.FileSets) {
			count = len(value.FileSets[current.FileSet])
		}
		result = append(result, RuleIdentity{ID: current.ID, DefinitionDigest: current.DefinitionDigest, EligibleFiles: count, RequiresFileReads: current.RequiresFileReads})
	}
	return result
}

// FilesForRule expands one frozen scope only when an execution diagnostic needs it.
func (value *ScanPlan) FilesForRule(current PlannedRule) []PlannedFile {
	indexes := value.FileSets[current.FileSet]
	result := make([]PlannedFile, 0, len(indexes))
	for _, i := range indexes {
		result = append(result, value.Files[i])
	}
	return result
}

// ValidateSelection checks the self-contained receipt identity and frozen source scope.
func ValidateSelection(summary SelectionSummary, expected []RuleIdentity, files []PlannedFile) bool {
	if summary.PolicyVersion != SelectionPolicyVersion || summary.CandidateDigest == "" || summary.CandidateCount <= 0 ||
		summary.SelectedCount != len(expected) || summary.ExcludedCount < 0 || summary.CandidateCount != summary.SelectedCount+summary.ExcludedCount ||
		summary.FilesDigest != valueDigest(files) || summary.SelectedDigest != valueDigest(expected) || summary.Digest != summaryDigest(summary) {
		return false
	}
	seen := make(map[string]bool, len(expected))
	for _, current := range expected {
		if current.ID == "" || current.DefinitionDigest == "" || current.EligibleFiles <= 0 || current.EligibleFiles > len(files) || seen[current.ID] {
			return false
		}
		seen[current.ID] = true
	}
	return true
}

// Validate rejects old or mutated plans before any scanner is invoked.
func (value *ScanPlan) Validate() error {
	if value == nil || value.SchemaVersion != SchemaVersion {
		return fmt.Errorf(invalidSelectionMessage)
	}
	digest, err := planDigest(*value)
	if err != nil || value.Digest == "" || digest != value.Digest || !ValidateSelection(value.Selection, value.ExpectedRules(), value.Files) {
		return fmt.Errorf(invalidSelectionMessage)
	}
	for _, set := range value.FileSets {
		previous := -1
		for _, i := range set {
			if i <= previous || i >= len(value.Files) {
				return fmt.Errorf(invalidSelectionMessage)
			}
			previous = i
		}
	}
	return nil
}

// ValidateCandidates rejects catalog changes, including rules excluded from execution.
func (value *ScanPlan) ValidateCandidates(values []rule.Rule) error {
	if value == nil {
		return fmt.Errorf(candidateMismatchMessage)
	}
	if len(value.Selection.RuleIDs) > 0 {
		selected, err := (&rule.RuleSet{Rules: values}).SelectIDs(value.Selection.RuleIDs)
		if err != nil {
			return fmt.Errorf(candidateMismatchMessage)
		}
		values = selected.Rules
	}
	candidates, err := normalizeRules(values, value.Selection.Modes)
	if err != nil || len(candidates) != value.Selection.CandidateCount || CandidateDigest(candidates, value.Selection.Modes, value.Selection.RuleIDs) != value.Selection.CandidateDigest {
		return fmt.Errorf(candidateMismatchMessage)
	}
	return nil
}

// CandidateDigest binds full definition identities and caller selectors before applicability filtering.
func CandidateDigest(candidates []PlannedRule, modes []rule.RuleMode, ids []string) string {
	identities := make([]RuleIdentity, 0, len(candidates))
	for _, current := range candidates {
		identities = append(identities, RuleIdentity{ID: current.ID, DefinitionDigest: current.DefinitionDigest})
	}
	sort.Slice(identities, func(i, j int) bool { return identities[i].ID < identities[j].ID })
	return valueDigest(struct {
		Rules   []RuleIdentity
		Modes   []rule.RuleMode
		RuleIDs []string
	}{identities, modes, normalizedStrings(ids)})
}

// DefinitionDigest exposes the canonical full definition identity for snapshot and execution checks.
func DefinitionDigest(current rule.Rule) (string, error) { return ruleDigest(current) }

// summaryDigest excludes its own digest from the canonical selection identity.
func summaryDigest(summary SelectionSummary) string { summary.Digest = ""; return valueDigest(summary) }

// valueDigest hashes JSON-only plan contracts; these concrete values cannot contain unsupported types.
func valueDigest(value any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return digestBytes(encoded)
}
