package resultdedup

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
)

// TestCoveredSchemePreservesOriginalEvidenceAndProvenance checks contiguous occurrence coverage.
func TestCoveredSchemePreservesOriginalEvidenceAndProvenance(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*Candidate, *Candidate)
		want   []int
	}{
		{"covered suffix", func(*Candidate, *Candidate) {}, []int{0}},
		{"different invocation", func(_ *Candidate, s *Candidate) { s.Chain.Relations[0].Identity = "other-call" }, []int{0, 1}},
		{"stronger short evidence", func(_ *Candidate, s *Candidate) { s.Chain.Confidence = 1 }, []int{0, 1}},
		{"incomplete long", func(l *Candidate, _ *Candidate) { l.Incomplete = true }, []int{0, 1}},
		{"different claim", func(_ *Candidate, s *Candidate) { s.Contract = "another-proof-duty" }, []int{0, 1}},
	} {
		t.Run(test.name, func(t *testing.T) {
			short := observation("z", "Command", 10)
			short.Chain.Nodes = []string{"entry", "Command"}
			short.Chain.Relations = []chaindedup.Relation{{Identity: "call"}}
			long := observation("a", "Command", 10)
			long.Chain.Nodes = []string{"prefix", "entry", "Command"}
			long.Chain.Relations = []chaindedup.Relation{{Identity: "prefix-call"}, {Identity: "call"}}
			prefix := long.Chain.Chain.Nodes[0]
			prefix.ID = "prefix"
			long.Chain.Chain.Nodes = append([]chainfuncsflow.Node{prefix}, long.Chain.Chain.Nodes...)
			long.Chain.Chain.Edges = append([]chainfuncsflow.Edge{{Identity: "prefix-call", Transition: chainfuncsflow.TransitionCall}}, long.Chain.Chain.Edges...)
			test.change(&long, &short)
			got, err := DeduplicateRuleResults([]Candidate{long, short}, Options{Scheme: SchemeCovered})
			require.NoError(t, err)
			var indexes []int
			for _, selection := range got {
				indexes = append(indexes, selection.Index)
			}
			require.Equal(t, test.want, indexes)
			if len(test.want) == 1 {
				require.Equal(t, []Match{{RuleID: "a", RuleName: "a", RecordID: "a-record"}, {RuleID: "z", RuleName: "z", RecordID: "z-record"}}, got[0].Matches)
				long.Chain.OperationID, short.Chain.OperationID = "exact-call", "exact-call"
				direct := Candidate{Category: long.Category, Contract: long.Contract, Context: long.Context,
					Chain:   chaindedup.Candidate{DirectOperation: true, OperationID: "exact-call", StableKey: "0"},
					Matches: []Match{{RuleID: "syntax", RecordID: "direct"}}}
				combined, err := DeduplicateRuleResults([]Candidate{direct, short, long}, Options{Scheme: SchemeCovered})
				require.NoError(t, err)
				require.Len(t, combined, 1)
				require.Equal(t, 2, combined[0].Index)
				require.Equal(t, got[0].Identity, combined[0].Identity)
				require.Equal(t, []Match{long.Matches[0], direct.Matches[0], short.Matches[0]}, combined[0].Matches)
			}
		})
	}
}
