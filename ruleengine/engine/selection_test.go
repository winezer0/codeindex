package engine

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/ruleengine/plan"
	"github.com/winezer0/codeindex/ruleengine/rule"
)

// TestEmptySelectionAndTamperedPlan checks empty plan cancellation and mutation before scanning.
func TestEmptySelectionAndTamperedPlan(t *testing.T) {
	base, _ := executionEngine(t)
	java := base.rules.Rules[0]
	java.Languages = []string{"java"}
	scanner := New(Resources{}, &rule.RuleSet{Rules: []rule.Rule{java}}, base.config)
	frozen, err := scanner.BuildPlan(t.Context(), PlanInput{Modes: []rule.RuleMode{rule.ModeCF}, Targets: []plan.Target{{Path: "main.go"}}})
	require.NoError(t, err)
	require.Empty(t, frozen.Rules)
	require.Equal(t, 1, frozen.Selection.ExcludedCount)
	report, err := scanner.ExecutePlan(t.Context(), frozen)
	require.NoError(t, err)
	require.Empty(t, report.Rules)
	require.Nil(t, report.TextSearch)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	report, err = scanner.ExecutePlan(ctx, frozen)
	require.ErrorIs(t, err, context.Canceled)
	require.Len(t, report.Failures, 1)
	require.Equal(t, contextCancelledCode, report.Failures[0].Code)
	scanner.rules.Rules[0].Description = "changed excluded definition"
	report, err = scanner.ExecutePlan(t.Context(), frozen)
	require.Error(t, err)
	require.Len(t, report.Failures, 1)
	require.Equal(t, rulePlanChangedCode, report.Failures[0].Code)
	require.Nil(t, report.TextSearch)
	encoded, err := json.Marshal(frozen)
	require.NoError(t, err)
	var changed plan.ScanPlan
	require.NoError(t, json.Unmarshal(encoded, &changed))
	changed.Files = nil
	report, err = scanner.ExecutePlan(t.Context(), &changed)
	require.EqualError(t, err, "scan plan: invalid selection or plan digest")
	require.Nil(t, report.TextSearch)
}

// TestRepositorySelectionExcludesRules checks the standalone repository scan uses the shared selector.
func TestRepositorySelectionExcludesRules(t *testing.T) {
	base, _ := executionEngine(t)
	java := base.rules.Rules[0]
	java.ID, java.Languages = "java", []string{"java"}
	base.rules.Rules = append(base.rules.Rules, java)
	frozen, err := base.BuildRepositoryPlan(t.Context(), "call", "text", "java")
	require.NoError(t, err)
	require.Equal(t, []string{"call", "java", "text"}, frozen.Selection.RuleIDs)
	require.Equal(t, 3, frozen.Selection.CandidateCount)
	require.Equal(t, 2, frozen.Selection.SelectedCount)
	report, err := base.ExecutePlan(t.Context(), frozen)
	require.NoError(t, err)
	require.Equal(t, []string{"call", "text"}, []string{report.Rules[0].RuleID, report.Rules[1].RuleID})
	require.Len(t, report.Findings, 2)
}
