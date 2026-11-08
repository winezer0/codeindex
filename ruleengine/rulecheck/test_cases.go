package rulecheck

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/winezer0/codeindex/ruleengine/rule"
)

// TestCaseResult contains the observed outcome of one embedded rule fixture.
type TestCaseResult struct {
	Name         string               `json:"name"`
	Expect       rule.TestExpectation `json:"expect"`
	Matched      bool                 `json:"matched"`
	Passed       bool                 `json:"passed"`
	FindingCount int                  `json:"finding_count"`
	Error        string               `json:"error,omitempty"`
}

// TestReport contains results for every embedded fixture on a rule.
type TestReport struct {
	RuleName   string           `json:"rule_name"`
	Passed     bool             `json:"passed"`
	DurationMS int64            `json:"duration_ms"`
	Cases      []TestCaseResult `json:"cases"`
}

// ValidateTestCases executes every embedded fixture using the production rule semantics.
func ValidateTestCases(ctx context.Context, current *rule.Rule) (TestReport, error) {
	started := time.Now()
	report := TestReport{}
	if ctx == nil {
		return report, fmt.Errorf("context is required")
	}
	if current == nil {
		return report, fmt.Errorf("rule is required")
	}
	report.RuleName = current.Name
	if err := current.Validate(); err != nil {
		return report, fmt.Errorf("invalid rule %q: %w", current.Name, err)
	}
	if len(current.TestCases) == 0 {
		return report, fmt.Errorf("rule %q has no test cases", current.Name)
	}

	report.Passed = true
	for _, testCase := range current.TestCases {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		result := executeTestCase(ctx, current, testCase)
		report.Cases = append(report.Cases, result)
		if !result.Passed {
			report.Passed = false
		}
	}
	report.DurationMS = time.Since(started).Milliseconds()
	return report, nil
}

func executeTestCase(ctx context.Context, current *rule.Rule, testCase rule.RuleTestCase) TestCaseResult {
	result := TestCaseResult{Name: testCase.Name, Expect: testCase.Expect}
	files := make([]SampleFile, 0, len(testCase.Files))
	for _, file := range testCase.Files {
		code, err := FixtureSource(file)
		if err != nil {
			result.Error = err.Error()
			return result
		}
		files = append(files, SampleFile{Path: file.Path, Code: code})
	}
	language := strings.TrimSpace(testCase.Language)
	if language == "" && len(current.Languages) == 1 {
		language = strings.TrimSpace(current.Languages[0])
	}
	if language == "" {
		language = "text"
	}

	effectiveRule := current
	if current.GetLocate() == rule.LocateNode {
		copy := *current
		copy.Languages = []string{language}
		effectiveRule = &copy
	}
	var err error
	result.FindingCount, err = ExecuteFixture(ctx, effectiveRule, files)
	result.Matched = result.FindingCount > 0
	if err != nil {
		result.Error = err.Error()
		return result
	}
	result.Passed = result.Matched == (testCase.Expect == rule.TestExpectMatch)
	return result
}
