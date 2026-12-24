package resultdedup

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
)

// TestRuleStepsPreserveOriginalProvenance carries every rule through representative changes.
func TestRuleStepsPreserveOriginalProvenance(t *testing.T) {
	a, b, c := observation("a", "Command", 10), observation("b", "Output", 11), observation("c", "Command", 10)
	b.Chain.Confidence = 1
	a.DuplicateChains = []string{"old.go:2:Read → old.go:7:Run"}
	steps := []chaindedup.Step{chaindedup.StepExact, chaindedup.StepNearbyLine, chaindedup.StepExact}
	got, err := DeduplicateRuleResults([]Candidate{a, b, c}, Options{Steps: steps})
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, 1, got[0].Index)
	require.Equal(t, []Match{a.Matches[0], b.Matches[0], c.Matches[0]}, got[0].Matches)
	require.Equal(t, []string{"main.go:1:main → main.go:10:Command", "old.go:2:Read → old.go:7:Run"}, got[0].DuplicateChains)
	require.Equal(t, 10, got[0].SinkLineMin)
	require.Equal(t, 11, got[0].SinkLineMax)
	retained := b
	retained.Matches, retained.DuplicateChains = got[0].Matches, got[0].DuplicateChains
	retained.SinkLineMin, retained.SinkLineMax = got[0].SinkLineMin, got[0].SinkLineMax
	again, err := DeduplicateRuleResults([]Candidate{retained}, Options{Steps: steps})
	require.NoError(t, err)
	expected := got[0]
	expected.Index = 0
	require.Equal(t, []Selection{expected}, again)
	require.Equal(t, []chaindedup.Step{chaindedup.StepExact, chaindedup.StepNearbyLine, chaindedup.StepExact}, steps)
}

// TestDefaultAndCustomRuleStepsKeepIncompleteIndependently closes the old default isolation gap.
func TestDefaultAndCustomRuleStepsKeepIncompleteIndependently(t *testing.T) {
	for _, options := range []Options{
		{}, {Scheme: SchemeFunctionFlow},
		{Steps: []chaindedup.Step{chaindedup.StepExact, chaindedup.StepFunctionFlow}},
	} {
		for _, entryIncomplete := range []bool{false, true} {
			a, b := observation("a", "Command", 10), observation("b", "Command", 10)
			if entryIncomplete {
				b.Entry.Incomplete = true
			} else {
				b.Incomplete = true
			}
			got, err := DeduplicateRuleResults([]Candidate{a, b}, options)
			require.NoError(t, err)
			require.Len(t, got, 2)
			require.Equal(t, []Match{a.Matches[0]}, got[0].Matches)
			require.Equal(t, []Match{b.Matches[0]}, got[1].Matches)
		}
	}
}

// TestExplicitEmptyRuleStepsSkipDefaultFlow supports raw result inspection.
func TestExplicitEmptyRuleStepsSkipDefaultFlow(t *testing.T) {
	a, b := observation("a", "Command", 10), observation("b", "Command", 10)
	got, err := DeduplicateRuleResults([]Candidate{a, b}, Options{Steps: []chaindedup.Step{}})
	require.NoError(t, err)
	require.Equal(t, 0, got[0].Index)
	require.Equal(t, 1, got[1].Index)
	_, err = DeduplicateRuleResults(nil, Options{Steps: []chaindedup.Step{"unknown"}})
	require.ErrorIs(t, err, chaindedup.ErrUnsupportedPolicy)
}

// TestResolveStepsValidatesBeforeProjection checks public plan inspection and codec semantics.
func TestResolveStepsValidatesBeforeProjection(t *testing.T) {
	for _, options := range []Options{{Scheme: "unknown"}, {Scheme: SchemeExact, Steps: []chaindedup.Step{}}, {Steps: []chaindedup.Step{"unknown"}}} {
		_, err := options.ResolveSteps()
		require.Error(t, err)
	}
	got, err := (Options{}).ResolveSteps()
	require.NoError(t, err)
	require.Equal(t, []chaindedup.Step{chaindedup.StepEntries, chaindedup.StepExact, chaindedup.StepFunctionFlow, chaindedup.StepCovered, chaindedup.StepNearbyLine}, got)
	got, err = (Options{Scheme: SchemeFunctionFlow}).ResolveSteps()
	require.NoError(t, err)
	require.Equal(t, []chaindedup.Step{chaindedup.StepEntries, chaindedup.StepExact, chaindedup.StepFunctionFlow, chaindedup.StepCovered}, got)
	got, err = (Options{Steps: []chaindedup.Step{}}).ResolveSteps()
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Empty(t, got)
	require.True(t, chaindedup.Steps(nil).IsZero())
	require.False(t, (chaindedup.Steps{}).IsZero())
}
