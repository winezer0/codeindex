package engine

import (
	types "github.com/winezer0/codeindex/ruleengine/finding"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"testing"
)

// TestSortFindings_BySeverity verifies stable finding ordering after native migration.
func TestSortFindings_BySeverity(t *testing.T) {
	findings := []*types.Finding{
		{RuleName: "low-rule", RuleType: rule.ModeCF, Severity: rule.SeverityLow},
		{RuleName: "critical-rule", RuleType: rule.ModeTF, Severity: rule.SeverityCritical},
		{RuleName: "medium-rule", RuleType: rule.ModeCF, Severity: rule.SeverityMedium},
		{RuleName: "high-rule", RuleType: rule.ModeCF, Severity: rule.SeverityHigh},
	}
	sortFindings(findings)
	expected := []rule.Severity{
		rule.SeverityCritical,
		rule.SeverityHigh,
		rule.SeverityMedium,
		rule.SeverityLow,
	}
	for i := range expected {
		if findings[i].Severity != expected[i] {
			t.Errorf("position %d: expected Severity=%s, got %s", i, expected[i], findings[i].Severity)
		}
	}
}

// TestSortFindings_SameSeverityOrderedByName verifies stable finding ordering after native migration.
func TestSortFindings_SameSeverityOrderedByName(t *testing.T) {
	findings := []*types.Finding{
		{RuleName: "z-rule", Severity: rule.SeverityHigh},
		{RuleName: "a-rule", Severity: rule.SeverityHigh},
		{RuleName: "m-rule", Severity: rule.SeverityHigh},
	}
	sortFindings(findings)
	expected := []string{"a-rule", "m-rule", "z-rule"}
	for i := range expected {
		if findings[i].RuleName != expected[i] {
			t.Errorf("position %d: expected RuleName=%s, got %s", i, expected[i], findings[i].RuleName)
		}
	}
}

// TestSortFindings_AllSeverities verifies stable finding ordering after native migration.
func TestSortFindings_AllSeverities(t *testing.T) {
	findings := []*types.Finding{
		{RuleName: "info-x", Severity: rule.SeverityInfo},
		{RuleName: "high-x", Severity: rule.SeverityHigh},
		{RuleName: "critical-x", Severity: rule.SeverityCritical},
		{RuleName: "medium-x", Severity: rule.SeverityMedium},
		{RuleName: "low-x", Severity: rule.SeverityLow},
	}
	sortFindings(findings)
	expected := []rule.Severity{
		rule.SeverityCritical,
		rule.SeverityHigh,
		rule.SeverityMedium,
		rule.SeverityLow,
		rule.SeverityInfo,
	}
	for i := range expected {
		if findings[i].Severity != expected[i] {
			t.Errorf("position %d: expected Severity=%s, got %s", i, expected[i], findings[i].Severity)
		}
	}
}
