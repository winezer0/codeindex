package chaindedup

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
)

// TestOrderedStepsPreserveTheChosenRepresentative proves order is executed without implicit sorting.
func TestOrderedStepsPreserveTheChosenRepresentative(t *testing.T) {
	a, b := nearbyCandidate("Command", 10), nearbyCandidate("Command", 11)
	a.Candidate.StableKey, b.Candidate.StableKey = "a", "b"
	local := b.Candidate.Chain.Nodes[1]
	local.ID = "body-value"
	b.Candidate.Chain.Nodes = append(b.Candidate.Chain.Nodes[:2:2], local, b.Candidate.Chain.Nodes[2])
	b.Candidate.Chain.Edges = append(b.Candidate.Chain.Edges[:1:1],
		chainfuncsflow.Edge{Identity: "body-value", Transition: chainfuncsflow.TransitionLocal}, b.Candidate.Chain.Edges[1])
	b.Candidate.Confidence = .1
	inputs := []QueryCandidate{a, b}
	before, err := json.Marshal(inputs)
	require.NoError(t, err)
	for _, test := range []struct {
		name  string
		steps []Step
		want  []EntrySelection
	}{
		{"flow first", []Step{StepFunctionFlow, StepNearbyLine},
			[]EntrySelection{{Primary: 0, Alternatives: []int{1}, SinkLineMin: 10, SinkLineMax: 11}}},
		{"nearby first", []Step{StepNearbyLine, StepFunctionFlow},
			[]EntrySelection{{Primary: 1, Alternatives: []int{0}, SinkLineMin: 10, SinkLineMax: 11}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := DeduplicateChains(inputs, Options{Steps: test.steps})
			require.NoError(t, err)
			require.Equal(t, test.want, got)
		})
	}
	after, err := json.Marshal(inputs)
	require.NoError(t, err)
	require.Equal(t, before, after)
	require.Nil(t, inputs[0].Candidate.identities)
}

// TestPrimitiveStepsAreExplicit checks empty plans, unknown steps and endpoint behavior.
func TestPrimitiveStepsAreExplicit(t *testing.T) {
	a, b := nearbyCandidate("Command", 10), nearbyCandidate("Output", 11)
	for _, test := range []struct {
		name    string
		options Options
		want    []EntrySelection
	}{
		{"empty", Options{Steps: []Step{}}, []EntrySelection{{Primary: 0}, {Primary: 1}}},
		{"query default", Options{}, []EntrySelection{{Primary: 0}, {Primary: 1}}},
		{"endpoint-sensitive flow", Options{Steps: []Step{StepFunctionFlow}}, []EntrySelection{{Primary: 0}, {Primary: 1}}},
		{"API-independent flow", Options{Steps: []Step{StepFunctionFlow}, IgnoreEndpointAPI: true},
			[]EntrySelection{{Primary: 0, Alternatives: []int{1}}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := DeduplicateChains([]QueryCandidate{a, b}, test.options)
			require.NoError(t, err)
			require.Equal(t, test.want, got)
		})
	}
	for _, options := range []Options{
		{Steps: []Step{StepExact, "unknown"}},
		{Steps: []Step{""}},
	} {
		_, err := DeduplicateChains(nil, options)
		require.ErrorIs(t, err, ErrUnsupportedPolicy)
	}
	_, err := DeduplicateChains(nil, Options{Scheme: QueryExact, Steps: []Step{}})
	require.EqualError(t, err, "chaindedup: choose either scheme or steps")
}

// TestRepeatedNearbyStepsKeepHistory prevents a later stage expanding a previous five-line group.
func TestRepeatedNearbyStepsKeepHistory(t *testing.T) {
	a, b, c := nearbyCandidate("Command", 10), nearbyCandidate("Output", 14), nearbyCandidate("Start", 18)
	b.Candidate.Confidence = .9
	got, err := DeduplicateChains([]QueryCandidate{a, b, c},
		Options{Steps: []Step{StepNearbyLine, StepExact, StepNearbyLine, StepEntries}})
	require.NoError(t, err)
	require.Equal(t, []EntrySelection{
		{Primary: 1, Alternatives: []int{0}, SinkLineMin: 10, SinkLineMax: 14},
		{Primary: 2, SinkLineMin: 18, SinkLineMax: 18},
	}, got)
}

// TestBroadFlowIsNotSplitByLaterNearby keeps caller-selected broad consolidation irreversible.
func TestBroadFlowIsNotSplitByLaterNearby(t *testing.T) {
	a, b := nearbyCandidate("Command", 10), nearbyCandidate("Output", 20)
	got, err := DeduplicateChains([]QueryCandidate{a, b}, Options{
		Steps: []Step{StepFunctionFlow, StepNearbyLine, StepNearbyLine}, IgnoreEndpointAPI: true})
	require.NoError(t, err)
	require.Equal(t, []EntrySelection{{Primary: 0, Alternatives: []int{1}, SinkLineMin: 10, SinkLineMax: 20}}, got)
}

// TestEveryPrimitiveIsolatesIncompleteRecords verifies the same boundary through every stage.
func TestEveryPrimitiveIsolatesIncompleteRecords(t *testing.T) {
	for _, step := range []Step{StepEntries, StepSemantic, StepExact, StepCovered, StepFunctionFlow, StepNearbyLine} {
		t.Run(string(step), func(t *testing.T) {
			a, b := nearbyCandidate("Command", 10), nearbyCandidate("Command", 10)
			a.Incomplete, b.Entry.Incomplete = true, true
			got, err := DeduplicateChains([]QueryCandidate{a, b}, Options{Steps: []Step{step, step}})
			require.NoError(t, err)
			require.Equal(t, []EntrySelection{{Primary: 0}, {Primary: 1}}, got)
		})
	}
}

// TestCoveredAfterEntriesKeepsAmbiguousHandler proves coverage cannot undo route boundaries.
func TestCoveredAfterEntriesKeepsAmbiguousHandler(t *testing.T) {
	route, handler := entryPrefixCandidates()
	route.Confidence = 1
	other := route
	other.BindingKey, other.RootID, other.StableKey = "POST /other", "other", "other"
	other.Nodes = append([]string(nil), route.Nodes...)
	other.Nodes[0] = "other"
	var inputs []QueryCandidate
	for _, entry := range []EntryCandidate{route, handler, other} {
		chain := Candidate{Nodes: entry.Nodes, Edges: entry.Edges, GroupKey: entry.GroupKey, Confidence: entry.Confidence, StableKey: entry.StableKey}
		for _, identity := range entry.Occurrences {
			chain.Relations = append(chain.Relations, Relation{Identity: identity})
		}
		inputs = append(inputs, QueryCandidate{Candidate: chain, Entry: entry})
	}
	for _, steps := range [][]Step{{StepCovered}, {StepEntries, StepExact, StepCovered}, {StepEntries, StepCovered, StepCovered}} {
		groups, err := DeduplicateChains(inputs, Options{Steps: steps})
		require.NoError(t, err)
		require.ElementsMatch(t, []EntrySelection{{Primary: 0}, {Primary: 1}, {Primary: 2}}, groups)
	}
	groups, err := DeduplicateChains(inputs[:2], Options{Steps: []Step{StepEntries, StepCovered}})
	require.NoError(t, err)
	require.Equal(t, []EntrySelection{{Primary: 0, Alternatives: []int{1}}}, groups)
}
