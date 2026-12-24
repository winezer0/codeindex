package chaindedup

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
)

// nearbyCandidate supplies precise source, function and occurrence facts without graph reads.
func nearbyCandidate(api string, line int) QueryCandidate {
	entry := chainfuncsflow.Function{ID: "entry-body", Position: chainfuncsflow.Position{File: "entry.go", Line: 1, Column: 1}}
	body := chainfuncsflow.Function{ID: "exec-body", Position: chainfuncsflow.Position{File: "exec.go", Line: 5, Column: 1}}
	chain := chainfuncsflow.Chain{EndpointAPI: api, Nodes: []chainfuncsflow.Node{
		{ID: "entry", Owner: entry, Position: entry.Position},
		{ID: "exec", Owner: body, Position: body.Position},
		{ID: api, Owner: body, Position: chainfuncsflow.Position{File: "exec.go", Line: line, Column: 3}},
	}, Edges: []chainfuncsflow.Edge{{Identity: "entry-call", Transition: chainfuncsflow.TransitionCall}, {Identity: api, Transition: chainfuncsflow.TransitionLocal}}}
	return QueryCandidate{Candidate: Candidate{Chain: chain, Nodes: []string{"entry", "exec", api}, GroupKey: "query", State: "resolved", StableKey: api, Confidence: .8}}
}

// TestNearbyLineBoundaries covers precise ownership, source, state and interval boundaries.
func TestNearbyLineBoundaries(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*QueryCandidate)
		merge  bool
	}{
		{"different endpoint APIs", func(*QueryCandidate) {}, true},
		{"five lines", func(c *QueryCandidate) { c.Candidate.Chain.Nodes[2].Position.Line = 15 }, true},
		{"six lines", func(c *QueryCandidate) { c.Candidate.Chain.Nodes[2].Position.Line = 16 }, false},
		{"other source", func(c *QueryCandidate) { c.Candidate.Chain.Nodes[0].ID = "another-entry" }, false},
		{"other source column", func(c *QueryCandidate) { c.Candidate.Chain.Nodes[0].Position.Column++ }, false},
		{"other function", func(c *QueryCandidate) {
			c.Candidate.Chain.Nodes[1].Owner.ID = "other"
			c.Candidate.Chain.Nodes[2].Owner.ID = "other"
		}, false},
		{"other file", func(c *QueryCandidate) { c.Candidate.Chain.Nodes[2].Position.File = "other.go" }, false},
		{"unknown line", func(c *QueryCandidate) { c.Candidate.Chain.Nodes[2].Position.Line = 0 }, false},
		{"unknown owner", func(c *QueryCandidate) { c.Candidate.Chain.Nodes[2].Owner.ID = "" }, false},
		{"unknown transition", func(c *QueryCandidate) { c.Candidate.Chain.Edges[1].Transition = "" }, false},
		{"unknown occurrence", func(c *QueryCandidate) { c.Candidate.Chain.Edges[1].Identity = "" }, false},
		{"unknown source column", func(c *QueryCandidate) { c.Candidate.Chain.Nodes[0].Position.Column = 0 }, false},
		{"unknown sink column", func(c *QueryCandidate) { c.Candidate.Chain.Nodes[2].Position.Column = 0 }, false},
		{"recursive flow", func(c *QueryCandidate) { c.Candidate.Chain.Edges[1].Transition = chainfuncsflow.TransitionCall }, false},
		{"other query boundary", func(c *QueryCandidate) { c.Candidate.GroupKey = "another" }, false},
		{"unknown query boundary", func(c *QueryCandidate) { c.Candidate.GroupKey = "" }, false},
		{"different state", func(c *QueryCandidate) { c.Candidate.State = "candidate" }, false},
		{"incomplete", func(c *QueryCandidate) { c.Incomplete = true }, false},
		{"incomplete entry", func(c *QueryCandidate) { c.Entry.Incomplete = true }, false},
		{"invalid saved range", func(c *QueryCandidate) { c.SinkLineMin = 10; c.SinkLineMax = 20 }, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			a, b := nearbyCandidate("Command", 10), nearbyCandidate("Output", 11)
			test.change(&b)
			inputs := []QueryCandidate{a, b}
			before, err := json.Marshal(inputs)
			require.NoError(t, err)
			got, err := DeduplicateChains(inputs, Options{Scheme: QueryNearbyLine})
			require.NoError(t, err)
			indexes := []int{}
			for _, group := range got {
				indexes = append(indexes, group.Primary)
			}
			if test.merge {
				require.Equal(t, []int{0}, indexes)
				require.Equal(t, []int{1}, got[0].Alternatives)
				require.Equal(t, 10, got[0].SinkLineMin)
				require.Equal(t, b.Candidate.Chain.Nodes[2].Position.Line, got[0].SinkLineMax)
			} else {
				require.Equal(t, []int{0, 1}, indexes)
			}
			after, err := json.Marshal(inputs)
			require.NoError(t, err)
			require.Equal(t, before, after)
		})
	}
}

// TestNearbyCallableSourceUsesBodyIdentity compares local operations without splitting their source body.
func TestNearbyCallableSourceUsesBodyIdentity(t *testing.T) {
	a, b := nearbyCandidate("Command", 10), nearbyCandidate("Output", 11)
	for _, candidate := range []*QueryCandidate{&a, &b} {
		candidate.Candidate.Chain.Nodes[0].ID = candidate.Candidate.Chain.Nodes[0].Owner.ID
	}
	a.Candidate.Chain.Nodes[0].Position.Line = 3
	b.Candidate.Chain.Nodes[0].Position.Line = 4
	a.Candidate.Chain.Edges[0].Identity = ""
	a.Candidate.Chain.Edges[0].ProjectionIdentity = "validated-dispatch"
	groups, err := DeduplicateChains([]QueryCandidate{a, b}, Options{Steps: []Step{StepNearbyLine}})
	require.NoError(t, err)
	require.Equal(t, []EntrySelection{{Primary: 0, Alternatives: []int{1}, SinkLineMin: 10, SinkLineMax: 11}}, groups)
	require.Empty(t, chainfuncsflow.ExactKey(a.Candidate.Chain))
}

// TestNearbyLineFullSpanAndRepeatedSelection prevents transitive expansion after choosing a later primary.
func TestNearbyLineFullSpanAndRepeatedSelection(t *testing.T) {
	a, b, c := nearbyCandidate("Command", 10), nearbyCandidate("Output", 14), nearbyCandidate("Start", 18)
	b.Candidate.Confidence = .9
	groups, err := DeduplicateChains([]QueryCandidate{a, b, c}, Options{Scheme: QueryNearbyLine})
	require.NoError(t, err)
	require.Equal(t, []EntrySelection{{Primary: 1, Alternatives: []int{0}, SinkLineMin: 10, SinkLineMax: 14}, {Primary: 2, SinkLineMin: 18, SinkLineMax: 18}}, groups)
	b.SinkLineMin, b.SinkLineMax = groups[0].SinkLineMin, groups[0].SinkLineMax
	c.SinkLineMin, c.SinkLineMax = 18, 18
	repeated, err := DeduplicateChains([]QueryCandidate{b, c}, Options{Scheme: QueryNearbyLine})
	require.NoError(t, err)
	require.Equal(t, []EntrySelection{{Primary: 0, SinkLineMin: 10, SinkLineMax: 14}, {Primary: 1, SinkLineMin: 18, SinkLineMax: 18}}, repeated)
	reversed, err := DeduplicateChains([]QueryCandidate{c, b, a}, Options{Scheme: QueryNearbyLine})
	require.NoError(t, err)
	require.Equal(t, []EntrySelection{{Primary: 1, Alternatives: []int{2}, SinkLineMin: 10, SinkLineMax: 14}, {Primary: 0, SinkLineMin: 18, SinkLineMax: 18}}, reversed)
}

// TestNearbyLinePrefersLongerFlow preserves the complete original chain over a shorter local projection.
func TestNearbyLinePrefersLongerFlow(t *testing.T) {
	a, b := nearbyCandidate("Command", 10), nearbyCandidate("Output", 11)
	local := b.Candidate.Chain.Nodes[1]
	local.ID = "local-value"
	b.Candidate.Chain.Nodes = append(b.Candidate.Chain.Nodes[:2:2], local, b.Candidate.Chain.Nodes[2])
	b.Candidate.Chain.Edges = append(b.Candidate.Chain.Edges[:1:1], chainfuncsflow.Edge{Identity: "local", Transition: chainfuncsflow.TransitionLocal}, b.Candidate.Chain.Edges[1])
	b.Candidate.Confidence = .1
	got, err := DeduplicateChains([]QueryCandidate{a, b}, Options{Scheme: QueryNearbyLine})
	require.NoError(t, err)
	require.Equal(t, []EntrySelection{{Primary: 1, Alternatives: []int{0}, SinkLineMin: 10, SinkLineMax: 11}}, got)
}
