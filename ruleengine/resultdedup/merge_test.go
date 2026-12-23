package resultdedup

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
)

// observation supplies one immutable rule match and its concrete function flow.
func observation(rule, api string, line int) Candidate {
	owner := chainfuncsflow.Function{ID: "body", Position: chainfuncsflow.Position{File: "main.go", Line: 1, Column: 1}}
	chain := chainfuncsflow.Chain{EndpointAPI: api,
		Nodes: []chainfuncsflow.Node{
			{ID: "entry", Name: "main", Owner: owner, Position: chainfuncsflow.Position{File: "main.go", Line: 1, Column: 1}},
			{ID: api, Name: api, Owner: owner, Position: chainfuncsflow.Position{File: "main.go", Line: line, Column: 3}},
		}, Edges: []chainfuncsflow.Edge{{Identity: api, Transition: chainfuncsflow.TransitionLocal}}}
	return Candidate{Chain: chaindedup.Candidate{Chain: chain, Confidence: .9, StableKey: rule},
		Category: "command", Contract: "data", Context: "route", Matches: []Match{{RuleID: rule, RuleName: rule, RecordID: rule + "-record"}}}
}

// TestMergeExactThenFunctionFlow checks raw, exact and API-independent result boundaries.
func TestMergeExactThenFunctionFlow(t *testing.T) {
	a, alias, alternative := observation("a", "Command", 10), observation("z", "Command", 10), observation("b", "Output", 12)
	inputs := []Candidate{alternative, alias, a}
	original := []Candidate{observation("b", "Output", 12), observation("z", "Command", 10), observation("a", "Command", 10)}
	got, err := DeduplicateRuleResults(inputs, Options{})
	require.NoError(t, err)
	flow, valid := chainfuncsflow.Project(a.Chain.Chain)
	require.True(t, valid)
	require.Equal(t, []Selection{{Index: 2, Identity: flow.Key(false),
		DuplicateChains: []string{"main.go:1:main → main.go:12:Output"},
		Matches:         []Match{{RuleID: "a", RuleName: "a", RecordID: "a-record"}, {RuleID: "b", RuleName: "b", RecordID: "b-record"}, {RuleID: "z", RuleName: "z", RecordID: "z-record"}}}}, got)
	require.Equal(t, original, inputs)
	for _, candidate := range []*Candidate{&a, &alias, &alternative} {
		candidate.Chain.Chain.Nodes[0].Owner = chainfuncsflow.Function{}
	}
	got, err = DeduplicateRuleResults([]Candidate{a, alias, alternative}, Options{})
	require.NoError(t, err)
	require.Equal(t, []int{0, 2}, []int{got[0].Index, got[1].Index})
	require.Equal(t, []Match{{RuleID: "a", RuleName: "a", RecordID: "a-record"}, {RuleID: "z", RuleName: "z", RecordID: "z-record"}}, got[0].Matches)
}

// TestMergeCompatibilityKeepsIndependentObservations checks contract, query and function boundaries.
func TestMergeCompatibilityKeepsIndependentObservations(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*Candidate)
	}{
		{"category", func(c *Candidate) { c.Category = "sql" }},
		{"contract", func(c *Candidate) { c.Contract = "state" }},
		{"context", func(c *Candidate) { c.Context = "other-route" }},
		{"query-group", func(c *Candidate) { c.Chain.GroupKey = "other-query" }},
		{"missing-contract", func(c *Candidate) { c.Contract = "" }},
		{"missing-category", func(c *Candidate) { c.Category = "" }},
		{"missing-owner", func(c *Candidate) { c.Chain.Chain.Nodes[0].Owner.ID = "" }},
		{"different-body", func(c *Candidate) {
			c.Chain.Chain.Nodes[1].Owner.ID = "closure"
			c.Chain.Chain.Edges[0].Transition = chainfuncsflow.TransitionCall
		}},
		{"recursion", func(c *Candidate) { c.Chain.Chain.Edges[0].Transition = chainfuncsflow.TransitionCall }},
		{"unknown-position", func(c *Candidate) { c.Chain.Chain.Edges[0].Identity = "" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			a, b := observation("a", "Command", 10), observation("b", "Output", 12)
			test.change(&b)
			got, err := DeduplicateRuleResults([]Candidate{b, a}, Options{})
			require.NoError(t, err)
			require.Equal(t, []int{1, 0}, []int{got[0].Index, got[1].Index})
		})
	}
}

// TestMergeMetadataAndRanking preserves real representatives and compacts rule provenance.
func TestMergeMetadataAndRanking(t *testing.T) {
	a, b, c := observation("a", "Command", 10), observation("b", "Output", 12), observation("c", "Output", 12)
	b.Chain.Confidence = 1
	c.Matches = append(c.Matches, a.Matches...)
	got, err := DeduplicateRuleResults([]Candidate{a, b, c}, Options{})
	require.NoError(t, err)
	require.Equal(t, 1, got[0].Index)
	require.Equal(t, []string{"main.go:1:main → main.go:10:Command"}, got[0].DuplicateChains)
	require.Equal(t, []Match{{RuleID: "a", RuleName: "a", RecordID: "a-record"}, {RuleID: "b", RuleName: "b", RecordID: "b-record"}, {RuleID: "c", RuleName: "c", RecordID: "c-record"}}, got[0].Matches)
	reversed, err := DeduplicateRuleResults([]Candidate{c, b, a}, Options{})
	require.NoError(t, err)
	require.True(t, reflect.DeepEqual(got, reversed))
	got, err = DeduplicateRuleResults(nil, Options{})
	require.NoError(t, err)
	require.Empty(t, got)
}

// TestExactContextDoesNotBlockExplicitFunctionReconciliation limits anchor ranges to exact matching.
func TestExactContextDoesNotBlockExplicitFunctionReconciliation(t *testing.T) {
	a, b := observation("a", "Command", 10), observation("b", "Command", 10)
	b.ExactContext = "different-range"
	got, err := DeduplicateRuleResults([]Candidate{a, b}, Options{})
	require.NoError(t, err)
	require.Len(t, got, 1)
	a.Chain.Chain.Nodes[0].Owner.ID, b.Chain.Chain.Nodes[0].Owner.ID = "", ""
	got, err = DeduplicateRuleResults([]Candidate{a, b}, Options{})
	require.NoError(t, err)
	require.Len(t, got, 2)
}

// TestMergeRetainsPriorDescriptions preserves compact history when a new representative wins.
func TestMergeRetainsPriorDescriptions(t *testing.T) {
	a, b := observation("a", "Command", 10), observation("b", "Output", 12)
	a.DuplicateChains = []string{"old.go:3:Read → old.go:9:Run", "main.go:1:main → main.go:12:Output"}
	b.Chain.Confidence = 1
	got, err := DeduplicateRuleResults([]Candidate{a, b}, Options{})
	require.NoError(t, err)
	require.Equal(t, []string{"main.go:1:main → main.go:10:Command", "old.go:3:Read → old.go:9:Run"}, got[0].DuplicateChains)
	require.Equal(t, []string{"old.go:3:Read → old.go:9:Run", "main.go:1:main → main.go:12:Output"}, a.DuplicateChains)
}
