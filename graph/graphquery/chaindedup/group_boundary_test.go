package chaindedup

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestRetentionPoliciesRespectGroups verifies ownership independently of path equality and ranking.
func TestRetentionPoliciesRespectGroups(t *testing.T) {
	for _, policy := range []RetentionPolicy{RetentionSemanticDedup, RetentionHighestConfidence, RetentionCoveredPathDedup, RetentionNodeEdgeDedup} {
		t.Run(string(policy), func(t *testing.T) {
			candidates := []Candidate{
				{Nodes: []string{"a", "b"}, GroupKey: "one", Edges: []string{string(basetypes.EdgeCalls)}, Confidence: 0.7, StableKey: "one-weak"},
				{Nodes: []string{"a", "b"}, GroupKey: "one", Edges: []string{string(basetypes.EdgeCalls)}, Confidence: 0.9, StableKey: "one-strong"},
				{Nodes: []string{"a", "b"}, GroupKey: "two", Edges: []string{string(basetypes.EdgeCalls)}, Confidence: 1, StableKey: "two-shared"},
				{Nodes: []string{"b", "c"}, GroupKey: "two", Edges: []string{string(basetypes.EdgeCalls)}, Confidence: 1, StableKey: "two-private"},
			}
			indexes, err := Retain(candidates, policy)
			require.NoError(t, err)
			var keys []string
			for _, index := range indexes {
				keys = append(keys, candidates[index].StableKey)
			}
			require.Equal(t, []string{"one-strong", "two-private", "two-shared"}, keys)
		})
	}
}
