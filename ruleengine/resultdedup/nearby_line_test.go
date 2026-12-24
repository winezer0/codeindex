package resultdedup

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
)

// TestNearbyPreservesEarlierWideFlowHistory prevents later stages from hiding a wide merge.
func TestNearbyPreservesEarlierWideFlowHistory(t *testing.T) {
	a, b := observation("a", "Open", 10), observation("b", "Create", 40)
	got, err := DeduplicateRuleResults([]Candidate{a, b}, Options{})
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, []Match{a.Matches[0], b.Matches[0]}, got[0].Matches)
	require.Equal(t, []string{"main.go:1:main → main.go:40:Create"}, got[0].DuplicateChains)
	require.Equal(t, 10, got[0].SinkLineMin)
	require.Equal(t, 40, got[0].SinkLineMax)
	primary := []Candidate{a, b}[got[0].Index]
	primary.Matches, primary.DuplicateChains = got[0].Matches, got[0].DuplicateChains
	primary.SinkLineMin, primary.SinkLineMax = got[0].SinkLineMin, got[0].SinkLineMax
	c := observation("c", "Write", 42)
	again, err := DeduplicateRuleResults([]Candidate{primary, c}, Options{Scheme: SchemeNearbyLine})
	require.NoError(t, err)
	require.Len(t, again, 2)
	want := got[0]
	want.Identity = chainfuncsflow.ExactKey(primary.Chain.Chain)
	require.Equal(t, want, again[0])
	require.Equal(t, []Match{c.Matches[0]}, again[1].Matches)
}

// TestDefaultRuleNearbyPreservesProvenance verifies the default execution and repeat history.
func TestDefaultRuleNearbyPreservesProvenance(t *testing.T) {
	a, b := observation("a", "Command", 10), observation("b", "Output", 14)
	before := []Candidate{a, b}
	got, err := DeduplicateRuleResults(before, Options{})
	require.NoError(t, err)
	want, err := DeduplicateRuleResults(before, Options{Steps: []chaindedup.Step{
		chaindedup.StepEntries, chaindedup.StepExact, chaindedup.StepFunctionFlow,
		chaindedup.StepCovered, chaindedup.StepNearbyLine,
	}})
	require.NoError(t, err)
	require.Equal(t, want, got)
	require.Len(t, got, 1)
	require.Equal(t, []Match{a.Matches[0], b.Matches[0]}, got[0].Matches)
	require.Equal(t, []Candidate{a, b}, before)
	primary := before[got[0].Index]
	primary.Matches, primary.DuplicateChains = got[0].Matches, got[0].DuplicateChains
	primary.SinkLineMin, primary.SinkLineMax = got[0].SinkLineMin, got[0].SinkLineMax
	again, err := DeduplicateRuleResults([]Candidate{primary}, Options{})
	require.NoError(t, err)
	expected := got[0]
	expected.Index = 0
	require.Equal(t, []Selection{expected}, again)
}

// TestNearbyLineRuleResults reuses the query algorithm for OR matches and independent rules.
func TestNearbyLineRuleResults(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*Candidate)
		merge  bool
	}{
		{"cross rule", func(*Candidate) {}, true},
		{"same rule OR matches", func(c *Candidate) { c.Matches = []Match{{RuleID: "a", RecordID: "second-match"}} }, true},
		{"different category", func(c *Candidate) { c.Category = "sql" }, false},
		{"different category", func(c *Candidate) { c.Category = "sql" }, false},
		{"different source", func(c *Candidate) { c.Chain.Chain.Nodes[0].ID = "other-entry" }, false},
		{"far sink", func(c *Candidate) { c.Chain.Chain.Nodes[1].Position.Line = 16 }, false},
		{"incomplete", func(c *Candidate) { c.Incomplete = true }, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			a, b := observation("a", "Command", 10), observation("z", "Output", 11)
			test.change(&b)
			got, err := DeduplicateRuleResults([]Candidate{a, b}, Options{Scheme: SchemeNearbyLine})
			require.NoError(t, err)
			if test.merge {
				require.Len(t, got, 1)
				require.Equal(t, 0, got[0].Index)
				require.Equal(t, 10, got[0].SinkLineMin)
				require.Equal(t, 11, got[0].SinkLineMax)
				require.Equal(t, []Match{a.Matches[0], b.Matches[0]}, got[0].Matches)
				require.Equal(t, []string{"main.go:1:main → main.go:11:Output"}, got[0].DuplicateChains)
			} else {
				require.Equal(t, []int{0, 1}, []int{got[0].Index, got[1].Index})
			}
		})
	}
}
