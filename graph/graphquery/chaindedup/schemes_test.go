package chaindedup

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
)

// schemeCandidate projects a fully known ordered chain without reading a graph.
func schemeCandidate(entry EntryCandidate) QueryCandidate {
	chain := chainfuncsflow.Chain{EndpointAPI: "sink"}
	for index, id := range entry.Nodes {
		position := chainfuncsflow.Position{File: "main.go", Line: index + 1, Column: 1}
		chain.Nodes = append(chain.Nodes, chainfuncsflow.Node{ID: id, Name: id, Position: position,
			Owner: chainfuncsflow.Function{ID: id, Name: id, Position: position}})
	}
	var relations []Relation
	for _, occurrence := range entry.Occurrences {
		chain.Edges = append(chain.Edges, chainfuncsflow.Edge{Identity: occurrence, Transition: chainfuncsflow.TransitionCall})
		relations = append(relations, Relation{Identity: occurrence})
	}
	return QueryCandidate{Candidate: Candidate{Nodes: entry.Nodes, Relations: relations, Chain: chain, GroupKey: entry.GroupKey, StableKey: entry.StableKey, Confidence: entry.Confidence}, Entry: entry}
}

// TestQuerySchemesComposeEntrySelection keeps original indexes through every stage.
func TestQuerySchemesComposeEntrySelection(t *testing.T) {
	route, handler := entryPrefixCandidates()
	for _, test := range []struct {
		scheme QueryScheme
		want   []EntrySelection
	}{
		{"", []EntrySelection{{Primary: 0}, {Primary: 1}}},
		{QueryExact, []EntrySelection{{Primary: 0}, {Primary: 1}}},
		{QueryEntries, []EntrySelection{{Primary: 1, Alternatives: []int{0}}}},
		{QueryCovered, []EntrySelection{{Primary: 1, Alternatives: []int{0}}}},
		{QueryFunctionFlow, []EntrySelection{{Primary: 1, Alternatives: []int{0}}}},
		{QueryCompact, []EntrySelection{{Primary: 0}, {Primary: 1}}},
	} {
		t.Run(string(test.scheme), func(t *testing.T) {
			inputs := []QueryCandidate{schemeCandidate(handler), schemeCandidate(route)}
			before, err := json.Marshal(inputs)
			require.NoError(t, err)
			got, err := SelectQuery(inputs, test.scheme)
			require.NoError(t, err)
			require.Equal(t, test.want, got)
			after, err := json.Marshal(inputs)
			require.NoError(t, err)
			require.Equal(t, before, after)
		})
	}
}

// TestQuerySchemesKeepIncompleteAndUnknownFacts prevents cosmetic selection hiding uncertainty.
func TestQuerySchemesKeepIncompleteAndUnknownFacts(t *testing.T) {
	route, _ := entryPrefixCandidates()
	for _, scheme := range []QueryScheme{QueryExact, QueryEntries, QueryCovered, QueryFunctionFlow, QueryCompact} {
		t.Run(string(scheme), func(t *testing.T) {
			a, b := schemeCandidate(route), schemeCandidate(route)
			a.Incomplete, b.Incomplete = true, true
			got, err := SelectQuery([]QueryCandidate{a, b}, scheme)
			require.NoError(t, err)
			require.Equal(t, []EntrySelection{{Primary: 0}, {Primary: 1}}, got)
		})
	}
	a, b := schemeCandidate(route), schemeCandidate(route)
	a.Candidate.Chain.Edges[0].Identity, b.Candidate.Chain.Edges[0].Identity = "", ""
	got, err := SelectQuery([]QueryCandidate{a, b}, QueryExact)
	require.NoError(t, err)
	require.Equal(t, []EntrySelection{{Primary: 0}, {Primary: 1}}, got)
	_, err = SelectQuery(nil, "unknown")
	require.ErrorIs(t, err, ErrUnsupportedPolicy)
}

// TestQuerySchemesDistinguishOccurrencesAndBranches checks explicit function and lossy modes.
func TestQuerySchemesDistinguishOccurrencesAndBranches(t *testing.T) {
	route, _ := entryPrefixCandidates()
	a, b := schemeCandidate(route), schemeCandidate(route)
	b.Candidate.StableKey = "z"
	b.Candidate.Chain.Edges[1].Identity = "another invocation"
	got, err := SelectQuery([]QueryCandidate{a, b}, QueryExact)
	require.NoError(t, err)
	require.Equal(t, []EntrySelection{{Primary: 0}, {Primary: 1}}, got)
	got, err = SelectQuery([]QueryCandidate{a, b}, QueryFunctionFlow)
	require.NoError(t, err)
	require.Equal(t, []EntrySelection{{Primary: 0, Alternatives: []int{1}}}, got)
	b.Candidate.Nodes = []string{"route", "handler", "interface", "sink"}
	b.Candidate.Chain.Nodes[2].Owner.ID = "interface"
	got, err = SelectQuery([]QueryCandidate{a, b}, QueryFunctionFlow)
	require.NoError(t, err)
	require.Equal(t, []EntrySelection{{Primary: 0}, {Primary: 1}}, got)
	got, err = SelectQuery([]QueryCandidate{a, b}, QueryCompact)
	require.NoError(t, err)
	require.Equal(t, []EntrySelection{{Primary: 0, Alternatives: []int{1}}}, got)
}
