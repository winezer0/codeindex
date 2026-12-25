package chaindedup

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestNamedPresetsMatchOrderedSteps proves aliases execute the exact advertised primitive order.
func TestNamedPresetsMatchOrderedSteps(t *testing.T) {
	for _, tc := range []struct {
		scheme QueryScheme
		steps  []Step
	}{
		{QueryConservative, []Step{StepEntries, StepExact}},
		{QueryBalanced, []Step{StepEntries, StepExact, StepCovered}},
		{QueryAggressive, []Step{StepEntries, StepExact, StepFunctionFlow, StepCovered, StepNearbyLine}},
	} {
		t.Run(string(tc.scheme), func(t *testing.T) {
			steps, err := (Options{Scheme: tc.scheme}).ResolveSteps()
			require.NoError(t, err)
			require.Equal(t, tc.steps, steps)
			a, b, c := nearbyCandidate("Command", 10), nearbyCandidate("Command", 11), nearbyCandidate("Output", 12)
			inputs := []QueryCandidate{a, b, c, a}
			actual, err := DeduplicateChains(inputs, Options{Scheme: tc.scheme})
			require.NoError(t, err)
			expected, err := DeduplicateChains(inputs, Options{Steps: tc.steps})
			require.NoError(t, err)
			require.Equal(t, expected, actual)
			_, err = DeduplicateChains(inputs, Options{Scheme: tc.scheme, Steps: []Step{}})
			require.Error(t, err)
			b.Incomplete = true
			kept, err := DeduplicateChains([]QueryCandidate{a, b}, Options{Scheme: tc.scheme})
			require.NoError(t, err)
			want := []EntrySelection{{Primary: 0}, {Primary: 1}}
			if tc.scheme == QueryAggressive {
				want[0].SinkLineMin, want[0].SinkLineMax = 10, 10
			}
			require.Equal(t, want, kept)
		})
	}
}
