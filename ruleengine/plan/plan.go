// Package plan builds deterministic scan plans from frozen source targets and rules.
package plan

import (
	"fmt"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/ruleengine/evidencekind"
	"github.com/winezer0/codeindex/ruleengine/rule"
)

// SchemaVersion identifies the serialized scan plan schema.
const SchemaVersion = "scan-plan/v4"

// ExecutionStatus is the shared contract for executing one frozen rule task.
type ExecutionStatus string

const (
	ExecutionPending       ExecutionStatus = "pending"
	ExecutionCompleted     ExecutionStatus = "completed"
	ExecutionNotApplicable ExecutionStatus = "not_applicable"
	ExecutionFailed        ExecutionStatus = "failed"
	ExecutionCancelled     ExecutionStatus = "cancelled"
	ExecutionTruncated     ExecutionStatus = "truncated"
	ExecutionIncomplete    ExecutionStatus = "incomplete"
)

// Target identifies one caller-selected repository-relative source file.
type Target struct {
	Path     string
	Language string
}

// Input contains the immutable inputs required to build a scan plan.
type Input struct {
	SourceRoot string
	Modes      []rule.RuleMode
	Rules      []rule.Rule
	Targets    []Target
	// RuleIDs uses the catalog selector contract: nil selects all; empty selects none.
	RuleIDs []string
}

// ScanPlan binds normalized rules and source files to one deterministic digest.
type ScanPlan struct {
	SchemaVersion string           `json:"schema_version"`
	Modes         []rule.RuleMode  `json:"modes"`
	Rules         []PlannedRule    `json:"rules"`
	Files         []PlannedFile    `json:"files"`
	Digest        string           `json:"digest"`
	Selection     SelectionSummary `json:"selection"`
	FileSets      [][]int          `json:"file_sets"`
}

// PlannedRule records one normalized rule definition selected by the plan.
type PlannedRule struct {
	ID                string            `json:"id"`
	Mode              rule.RuleMode     `json:"match"`
	ConfirmationKind  evidencekind.Kind `json:"confirmation_kind"`
	Category          string            `json:"category"`
	Languages         []string          `json:"languages,omitempty"`
	Suffixes          []string          `json:"suffixes,omitempty"`
	DefinitionDigest  string            `json:"definition_digest"`
	TextSuffixes      []string          `json:"text_suffixes"`
	FileSet           int               `json:"file_set"`
	RequiresFileReads bool              `json:"requires_file_reads"`
}

// PlannedFile records one normalized source target and its frozen content digest.
type PlannedFile struct {
	Path          string `json:"path"`
	Language      string `json:"language,omitempty"`
	ContentDigest string `json:"content_digest"`
}

// Build creates a deterministic scan plan from caller-provided source targets.
func Build(input Input) (*ScanPlan, error) {
	if input.SourceRoot == "" {
		return nil, fmt.Errorf("scan plan: source root is required")
	}
	modes, err := normalizeModes(input.Modes)
	if err != nil {
		return nil, err
	}
	if input.RuleIDs != nil {
		selected, err := (&rule.RuleSet{Rules: input.Rules}).SelectIDs(input.RuleIDs)
		if err != nil {
			return nil, err
		}
		input.Rules = selected.Rules
	}
	rules, err := normalizeRules(input.Rules, modes)
	if err != nil {
		return nil, err
	}
	files, err := normalizeTargets(input.SourceRoot, input.Targets)
	if err != nil {
		return nil, err
	}
	selected, sets, summary := selectRules(rules, files, modes, input.RuleIDs)
	plan := &ScanPlan{
		SchemaVersion: SchemaVersion,
		Modes:         modes,
		Rules:         selected,
		Files:         files,
		Selection:     summary,
		FileSets:      sets,
	}
	digest, err := planDigest(*plan)
	if err != nil {
		return nil, err
	}
	plan.Digest = digest
	return plan, nil
}

// EligibleFiles returns plan files compatible with a rule's text suffixes.
func EligibleFiles(files []PlannedFile, current *rule.Rule) []PlannedFile {
	suffixes, err := current.TextSuffixes()
	if err != nil {
		return nil
	}
	if len(suffixes) == 0 {
		return append([]PlannedFile{}, files...)
	}
	result := make([]PlannedFile, 0, len(files))
	for _, file := range files {
		for _, suffix := range suffixes {
			if strings.HasSuffix(strings.ToLower(file.Path), suffix) {
				result = append(result, file)
				break
			}
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Path < result[j].Path })
	return result
}
