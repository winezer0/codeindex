package codematch

import (
	"fmt"
	"slices"

	"github.com/winezer0/codeindex/pkg/textsearch"
)

const (
	budgetTruncated   = "text search budget truncated"
	incompleteMessage = "codematch: incomplete scan (%d issue(s))"
	IssueBudget       = "budget_truncated"
)

// IncompleteIssue retains the native issue code and affected rule patterns.
type IncompleteIssue struct {
	Code     string
	FilePath string
	Patterns []string
	Reason   string
}

// IncompleteScanError reports limitations without discarding partial matches.
type IncompleteScanError struct {
	Issues []IncompleteIssue
}

// Error returns a concise summary; structured issues retain full evidence.
func (err *IncompleteScanError) Error() string {
	return fmt.Sprintf(incompleteMessage, len(err.Issues))
}

// assignIssues routes diagnostics to their rules without parsing display text.
func assignIssues(result *Result, diagnostics textsearch.Diagnostics, owners map[string]patternOwner) {
	issues := make([][]IncompleteIssue, len(result.Errors))
	for _, issue := range diagnostics.Issues {
		for index, patterns := range affectedRules(issue, owners) {
			issues[index] = append(issues[index], IncompleteIssue{
				Code: issue.Code, FilePath: issue.FilePath, Patterns: patterns, Reason: issue.Reason,
			})
		}
	}
	if hasGlobalTruncation(diagnostics.Reasons) {
		for _, owner := range owners {
			index := owner.ruleIndex
			if len(issues[index]) > 0 && issues[index][len(issues[index])-1].Code == IssueBudget {
				continue
			}
			issues[index] = append(issues[index], IncompleteIssue{Code: IssueBudget, Reason: budgetTruncated})
		}
	}
	for index := range issues {
		if len(issues[index]) > 0 && result.Errors[index] == nil {
			result.Errors[index] = &IncompleteScanError{Issues: issues[index]}
		}
	}
}

// affectedRules groups one issue's expressions by their owning rule.
func affectedRules(issue textsearch.Issue, owners map[string]patternOwner) map[int][]string {
	result := make(map[int][]string)
	if len(issue.PatternIDs) == 0 {
		for _, owner := range owners {
			result[owner.ruleIndex] = nil
		}
		return result
	}
	for _, id := range issue.PatternIDs {
		owner, exists := owners[id]
		if !exists || slices.Contains(result[owner.ruleIndex], owner.expression) {
			continue
		}
		result[owner.ruleIndex] = append(result[owner.ruleIndex], owner.expression)
	}
	return result
}

// hasGlobalTruncation distinguishes shared limits from individual pattern limits.
func hasGlobalTruncation(reasons []string) bool {
	for _, reason := range reasons {
		switch reason {
		case textsearch.ReasonMaxFiles, textsearch.ReasonMaxTotalBytes, textsearch.ReasonMaxMatches, textsearch.ReasonMaxPatternChecks:
			return true
		}
	}
	return false
}
