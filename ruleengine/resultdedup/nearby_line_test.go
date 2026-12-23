package resultdedup

import (
	"testing"

	"github.com/stretchr/testify/require"
)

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
		{"different obligation", func(c *Candidate) { c.Contract = "call-only" }, false},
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
