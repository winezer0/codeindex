package resultdedup

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
)

// TestExplicitSchemesSeparateExactAndAPIFreeFlow preserves caller-selected boundaries.
func TestExplicitSchemesSeparateExactAndAPIFreeFlow(t *testing.T) {
	for _, test := range []struct {
		scheme Scheme
		want   []int
	}{
		{SchemeExact, []int{0, 2}}, {SchemeEntries, []int{0, 2}}, {SchemeCovered, []int{0, 2}},
		{SchemeFunctionFlow, []int{0}},
	} {
		t.Run(string(test.scheme), func(t *testing.T) {
			inputs := []Candidate{observation("a", "Command", 10), observation("z", "Command", 10), observation("b", "Output", 12)}
			for index := range inputs {
				inputs[index].Chain.Nodes = []string{"entry", inputs[index].Chain.Chain.EndpointAPI}
				inputs[index].Chain.Relations = []chaindedup.Relation{{Identity: inputs[index].Chain.Chain.Edges[0].Identity}}
			}
			before, err := json.Marshal(inputs)
			require.NoError(t, err)
			got, err := DeduplicateRuleResults(inputs, Options{Scheme: test.scheme})
			require.NoError(t, err)
			var indexes []int
			for _, selection := range got {
				indexes = append(indexes, selection.Index)
			}
			require.Equal(t, test.want, indexes)
			after, err := json.Marshal(inputs)
			require.NoError(t, err)
			require.Equal(t, before, after)
			require.Equal(t, Match{RuleID: "z", RuleName: "z", RecordID: "z-record"}, got[0].Matches[len(got[0].Matches)-1])
		})
	}
	_, err := DeduplicateRuleResults(nil, Options{Scheme: "unknown"})
	require.EqualError(t, err, "resultdedup: unsupported scheme \"unknown\"")
	_, err = DeduplicateRuleResults(nil, Options{Scheme: "operation"})
	require.EqualError(t, err, "resultdedup: unsupported scheme \"operation\"")
	_, err = DeduplicateRuleResults(nil, Options{Scheme: SchemeExact, Steps: []chaindedup.Step{chaindedup.StepEntries}})
	require.EqualError(t, err, "resultdedup: choose either scheme or steps")
}

// TestOperationCoverageRequiresUniqueCompatibleOwner preserves branches and unknown operations.
func TestOperationCoverageRequiresUniqueCompatibleOwner(t *testing.T) {
	for _, test := range []struct {
		name           string
		change         func(*Candidate, *Candidate)
		duplicateOwner bool
		want           []int
	}{
		{"same exact operation", func(*Candidate, *Candidate) {}, false, []int{0}},
		{"other call on same line", func(_ *Candidate, d *Candidate) { d.Chain.OperationID = "second-call" }, false, []int{0, 1}},
		{"unknown operation", func(_ *Candidate, d *Candidate) { d.Chain.OperationID = "" }, false, []int{0, 1}},
		{"different category", func(_ *Candidate, d *Candidate) { d.Category = "sql" }, false, []int{0, 1}},
		{"incomplete owner", func(c *Candidate, _ *Candidate) { c.Incomplete = true }, false, []int{0, 1}},
		{"two real branches", func(*Candidate, *Candidate) {}, true, []int{0, 2}},
	} {
		t.Run(test.name, func(t *testing.T) {
			chain := observation("a", "Command", 10)
			chain.Chain.OperationID = "main.go:10:3:10:25:body"
			direct := Candidate{Chain: chaindedup.Candidate{StableKey: "z", OperationID: chain.Chain.OperationID, DirectOperation: true}, Category: chain.Category, Matches: []Match{{RuleID: "syntax", RecordID: "direct"}}}
			test.change(&chain, &direct)
			inputs := []Candidate{chain, direct}
			if test.duplicateOwner {
				other := observation("other", "Command", 10)
				other.Chain.StableKey = "zz"
				other.Chain.Chain.Nodes[0].ID = "second-entry"
				other.Chain.OperationID = chain.Chain.OperationID
				inputs = append(inputs, other)
			}
			got, err := DeduplicateRuleResults(inputs, Options{Scheme: SchemeCovered})
			require.NoError(t, err)
			var indexes []int
			for _, item := range got {
				indexes = append(indexes, item.Index)
			}
			require.Equal(t, test.want, indexes)
			if test.duplicateOwner {
				require.Equal(t, []Match{chain.Matches[0], direct.Matches[0]}, got[0].Matches)
				require.Equal(t, []Match{inputs[2].Matches[0], direct.Matches[0]}, got[1].Matches)
			}
			if len(test.want) == 1 {
				require.Equal(t, []Match{{RuleID: "a", RuleName: "a", RecordID: "a-record"}, {RuleID: "syntax", RecordID: "direct"}}, got[0].Matches)
			}
		})
	}
}
