package engine

import (
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"testing"
)

// TestRepositoryPlanUsesIDs preserves same-name checks on one shared path through execution.
func TestRepositoryPlanUsesIDs(t *testing.T) {
	original, _ := executionEngine(t)
	first := original.rules.Rules[0]
	second := first
	second.ID = "second"
	second.Description = "second independent rule"
	scanner := New(original.resources, &rule.RuleSet{Rules: []rule.Rule{first, second}}, original.config)
	frozen, err := scanner.BuildRepositoryPlan(t.Context())
	require.NoError(t, err)
	require.Equal(t, "call", frozen.Rules[0].ID)
	require.Equal(t, "second", frozen.Rules[1].ID)
	result, err := scanner.ExecutePlan(t.Context(), frozen)
	require.NoError(t, err)
	ids := []string{}
	for _, item := range result.Findings {
		require.Equal(t, first.Name, item.RuleName)
		ids = append(ids, item.RuleID)
	}
	require.Equal(t, []string{"call", "second"}, ids)
	require.Equal(t, ExecutionCompleted, result.Rules[0].Status)
	require.Equal(t, ExecutionCompleted, result.Rules[1].Status)
}
