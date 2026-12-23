package engine

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	types "github.com/winezer0/codeindex/ruleengine/finding"
	"github.com/winezer0/codeindex/ruleengine/rule"
)

// TestSelectFindingsPreservesRulePathOwnership keeps each rule's private and shared paths independent.
func TestSelectFindingsPreservesRulePathOwnership(t *testing.T) {
	for _, policy := range []PathRetentionPolicy{PathRetentionSemanticDedup, PathRetentionHighestConfidence, PathRetentionCoveredPathDedup, PathRetentionNodeEdgeDedup} {
		t.Run(string(policy), func(t *testing.T) {
			first := nodeSequenceFinding("rule-a", 0.9, "a-private", "a", "b")
			sharedA := nodeSequenceFinding("rule-a", 0.7, "a-shared", "b", "c")
			sharedB := nodeSequenceFinding("rule-b", 1, "b-shared", "b", "c")
			last := nodeSequenceFinding("rule-b", 1, "b-private", "c", "d")
			duplicate := nodeSequenceFinding("rule-a", 0.5, "a-duplicate", "a", "b")
			config := NewEngineConfig()
			config.PathRetention = policy
			scanner := New(Resources{}, &rule.RuleSet{}, config)
			for _, input := range [][]*types.Finding{
				{first, sharedA, sharedB, last, duplicate},
				{duplicate, last, sharedB, sharedA, first},
			} {
				before, err := json.Marshal(input)
				require.NoError(t, err)
				result := scanner.selectFindings(input)
				owned := make(map[string][]string)
				for _, finding := range result {
					owned[finding.RuleName] = append(owned[finding.RuleName], finding.Message)
				}
				require.Equal(t, map[string][]string{
					"rule-a": {"a-private", "a-shared"},
					"rule-b": {"b-shared", "b-private"},
				}, owned)
				after, err := json.Marshal(input)
				require.NoError(t, err)
				require.Equal(t, string(before), string(after))
			}
		})
	}
}

// TestNativeScanPreservesSharedPathRules exercises matching, rule binding and public result selection.
func TestNativeScanPreservesSharedPathRules(t *testing.T) {
	owner, _ := executionEngine(t)
	first := owner.rules.Rules[0]
	second := first
	second.ID = "call-second"
	second.Name, second.Description = "call-second", "independent check on the shared path"
	for _, policy := range []PathRetentionPolicy{PathRetentionSemanticDedup, PathRetentionHighestConfidence, PathRetentionCoveredPathDedup, PathRetentionNodeEdgeDedup} {
		t.Run(string(policy), func(t *testing.T) {
			config := NewEngineConfig()
			config.SourceRoot, config.PathRetention = owner.SourceRoot(), policy
			scanner := New(owner.resources, &rule.RuleSet{Rules: []rule.Rule{first, second}}, config)
			findings, err := scanner.RunWithContext(t.Context())
			require.NoError(t, err)
			owned := make(map[string]string)
			for _, finding := range findings {
				owned[finding.RuleName] = finding.Description
				require.Equal(t, "app.Source", finding.Subject.QualName)
				require.Equal(t, "app.Sink", finding.Target.QualName)
				require.True(t, finding.SourceProven)
			}
			require.Len(t, findings, 2)
			require.Equal(t, map[string]string{first.Name: first.Description, second.Name: second.Description}, owned)
		})
	}
}

// TestStrictRetainsRuleQueryContexts protects separate roots and query shapes within the same rule.
func TestStrictRetainsRuleQueryContexts(t *testing.T) {
	first := nodeSequenceFinding("rule", 1, "root-a", "a", "b")
	second := nodeSequenceFinding("rule", 1, "root-b", "a", "b")
	third := nodeSequenceFinding("rule", 1, "source-only", "a", "b")
	first.RootID, first.QueryShape = "root-a", types.QueryShapePair
	second.RootID, second.QueryShape = "root-b", types.QueryShapePair
	third.RootID, third.QueryShape = "root-a", types.QueryShapeSourceOnly
	config := NewEngineConfig()
	config.PathRetention = PathRetentionNodeEdgeDedup
	scanner := New(Resources{}, &rule.RuleSet{}, config)
	require.ElementsMatch(t, []*types.Finding{first, second, third}, scanner.selectFindings([]*types.Finding{third, second, first}))
}
