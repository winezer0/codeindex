package resultdedup

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
)

// TestNamedRulePresetsPreserveCategoryAndOrigins checks preset delegation without cross-category merging.
func TestNamedRulePresetsPreserveCategoryAndOrigins(t *testing.T) {
	for _, scheme := range []Scheme{SchemeConservative, SchemeBalanced, SchemeAggressive} {
		t.Run(string(scheme), func(t *testing.T) {
			steps, err := (chaindedup.Options{Scheme: chaindedup.QueryScheme(scheme)}).ResolveSteps()
			require.NoError(t, err)
			resolved, err := (Options{Scheme: scheme}).ResolveSteps()
			require.NoError(t, err)
			require.Equal(t, steps, resolved)
			a, b, c := observation("a", "Command", 10), observation("b", "Command", 10), observation("c", "Command", 10)
			c.Category = "other-risk"
			inputs := []Candidate{a, b, c}
			expected, err := DeduplicateRuleResults(inputs, Options{Steps: steps})
			require.NoError(t, err)
			actual, err := DeduplicateRuleResults(inputs, Options{Scheme: scheme})
			require.NoError(t, err)
			require.Equal(t, expected, actual)
			require.Len(t, actual, 2)
			require.Equal(t, []Match{a.Matches[0], b.Matches[0]}, actual[0].Matches)
			require.Equal(t, []Match{c.Matches[0]}, actual[1].Matches)
			_, err = (Options{Scheme: scheme, Steps: []chaindedup.Step{}}).ResolveSteps()
			require.Error(t, err)
		})
	}
}
