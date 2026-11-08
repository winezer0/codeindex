package engine

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/ruleengine/rule"
)

// TestNativeEngineRuleSnapshot preserves nested caller-owned rules and audit requirements.
func TestNativeEngineRuleSnapshot(t *testing.T) {
	input := &rule.RuleSet{Rules: []rule.Rule{{Name: "immutable", Description: "Inspect release", Sources: []string{"Source"},
		TestCases: []rule.RuleTestCase{{Name: "sample", Expect: rule.TestExpectMatch, Files: []rule.RuleTestFile{{Path: "main.go", Content: "package main"}}}},
	}}}
	scanner := New(Resources{}, input)
	input.Rules[0].Description, input.Rules[0].Name, input.Rules[0].Sources[0] = "Changed", "mutated", "mutated-source"
	input.Rules[0].TestCases[0].Files[0].Content = "mutated"
	require.Equal(t, "Inspect release", scanner.rules.Rules[0].Description)
	require.Equal(t, "immutable", scanner.rules.Rules[0].Name)
	require.Equal(t, []string{"Source"}, scanner.rules.Rules[0].Sources)
	require.Equal(t, "package main", scanner.rules.Rules[0].TestCases[0].Files[0].Content)
}

// TestNativeEngineValidatesBeforeGraphRead proves invalid rules fail before borrowing even a closed owner.
func TestNativeEngineValidatesBeforeGraphRead(t *testing.T) {
	scanner, _ := executionEngine(t)
	require.NoError(t, scanner.Session().Close())
	scanner.rules.Rules[0].Severity = "invalid"
	findings, err := scanner.RunWithContext(t.Context())
	require.Error(t, err)
	require.Nil(t, findings)
	require.Contains(t, err.Error(), "severity")
	require.False(t, strings.Contains(err.Error(), "session is closed"))
}

// TestNativeEngineRejectsDuplicateNames prevents ambiguous rule execution and result ownership.
func TestNativeEngineRejectsDuplicateNames(t *testing.T) {
	scanner, _ := executionEngine(t)
	scanner.rules.Rules = append(scanner.rules.Rules, scanner.rules.Rules[0])
	findings, err := scanner.RunWithContext(t.Context())
	require.EqualError(t, err, `scanengine: duplicate rule name "call"`)
	require.Nil(t, findings)
}
