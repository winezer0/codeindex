package rulecheck

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/ruleengine/rule"
)

// TestValidateTestCasesBoundaries preserves explicit failures for invalid or missing fixtures.
func TestValidateTestCasesBoundaries(t *testing.T) {
	valid := rule.Rule{ConfirmationKind: "data", Name: "boundary", Description: "test", Severity: rule.SeverityMedium,
		Category: rule.CategoryFileOperation, Mode: rule.ModeNone, Locate: rule.LocateCode, Sinks: []string{"signal"}}
	for _, test := range []struct {
		name    string
		ctx     context.Context
		current *rule.Rule
		want    string
	}{
		{"nil context", nil, &valid, "context is required"},
		{"nil rule", context.Background(), nil, "rule is required"},
		{"invalid rule", context.Background(), &rule.Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Mode: "call"}, "name must not be empty"},
		{"missing cases", context.Background(), &valid, "no test cases"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := ValidateTestCases(test.ctx, test.current)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error=%v", err)
			}
		})
	}
	valid.TestCases = []rule.RuleTestCase{{Name: "missing source", Expect: rule.TestExpectMatch,
		Files: []rule.RuleTestFile{{Path: "main.go", Fixture: "vulndemo/missing-audit-fixture.go"}}}}
	result, err := ValidateTestCases(context.Background(), &valid)
	if err != nil || result.Passed || result.Cases[0].Error == "" {
		t.Fatalf("result=%#v err=%v", result, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ValidateTestCases(ctx, &valid); err != context.Canceled {
		t.Fatalf("cancellation error=%v", err)
	}
	valid.TestCases[0].Files[0] = rule.RuleTestFile{Path: "main.go", Content: "unrelated"}
	result, err = ValidateTestCases(context.Background(), &valid)
	if err != nil || result.Passed || result.Cases[0].Matched {
		t.Fatalf("unexpected rule match: %#v err=%v", result, err)
	}
}

func TestValidateTestCasesRunsPositiveAndNegativeCodeFixtures(t *testing.T) {
	current := &rule.Rule{ConfirmationKind: "data",
		Name: "config-secret", Description: "test embedded fixtures",
		Severity: rule.SeverityHigh, Category: rule.CategorySensitiveDataLeak,
		Mode: rule.ModeNone, Locate: rule.LocateCode, Suffixes: []string{".env"},
		Sinks: []string{`(?m)^password=.+$`},
		TestCases: []rule.RuleTestCase{
			{Name: "detects password", Expect: rule.TestExpectMatch, Files: []rule.RuleTestFile{{Path: "config.env", Content: "password=r7Kp9vQ2mL8x"}}},
			{Name: "ignores unrelated key", Expect: rule.TestExpectNoMatch, Files: []rule.RuleTestFile{{Path: "config.env", Content: "username=test"}}},
		},
	}

	report, err := ValidateTestCases(context.Background(), current)
	require.NoError(t, err)
	require.True(t, report.Passed, "report: %+v", report)
	require.Equal(t, []TestCaseResult{
		{Name: "detects password", Expect: rule.TestExpectMatch, Matched: true, Passed: true, FindingCount: 1},
		{Name: "ignores unrelated key", Expect: rule.TestExpectNoMatch, Matched: false, Passed: true, FindingCount: 0},
	}, report.Cases)
}

func TestValidateTestCasesRequiresActualCallPath(t *testing.T) {
	current := &rule.Rule{ConfirmationKind: "data",
		Name: "go-call-path", Description: "test embedded call path",
		Severity: rule.SeverityHigh, Category: rule.CategoryCommandInjection,
		Mode: rule.ModeCF, Locate: rule.LocateNode, Languages: []string{"go"},
		Sources: []string{"source"}, Sinks: []string{"sink"}, MaxDepth: 8,
		TestCases: []rule.RuleTestCase{
			{Name: "connected", Expect: rule.TestExpectMatch, Files: []rule.RuleTestFile{{Path: "main.go", Content: "package main\nfunc source() { sink() }\nfunc sink() {}\n"}}},
			{Name: "disconnected", Expect: rule.TestExpectNoMatch, Files: []rule.RuleTestFile{{Path: "main.go", Content: "package main\nfunc source() {}\nfunc sink() {}\n"}}},
		},
	}

	report, err := ValidateTestCases(context.Background(), current)
	require.NoError(t, err)
	require.True(t, report.Passed, "report: %+v", report)
	require.Positive(t, report.DurationMS)
}
