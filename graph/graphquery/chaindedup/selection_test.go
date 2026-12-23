package chaindedup

import (
	"errors"
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
)

// queryCandidate supplies a complete chain independently of any rule or business candidate.
func queryCandidate(site int, api string) Candidate {
	a := chainfuncsflow.Function{ID: "definition-A", Position: chainfuncsflow.Position{File: "main.go", Line: 1, Column: 1}}
	b := chainfuncsflow.Function{ID: "definition-B", Position: chainfuncsflow.Position{File: "exec.go", Line: 2, Column: 1}}
	return Candidate{Confidence: .8, Chain: chainfuncsflow.Chain{
		Nodes: []chainfuncsflow.Node{
			{ID: "input", Name: "main", Position: chainfuncsflow.Position{File: "main.go", Line: 12, Column: 1}, Owner: a},
			{ID: "sink", Name: "Run", Position: chainfuncsflow.Position{File: "exec.go", Line: site, Column: 1}, Owner: b},
		},
		Edges:       []chainfuncsflow.Edge{{Identity: string(rune(site)), Transition: chainfuncsflow.TransitionCall}},
		EndpointAPI: api,
	}}
}

// TestQueryPoliciesSeparateOccurrencesAndFunctionFlows checks the two levels without losing APIs.
func TestQueryPoliciesSeparateOccurrencesAndFunctionFlows(t *testing.T) {
	for _, test := range []struct {
		policy RetentionPolicy
		want   []int
	}{
		{RetentionExactChainDedup, []int{1, 2, 3}},
		{RetentionFunctionFlowDedup, []int{1, 3}},
	} {
		t.Run(string(test.policy), func(t *testing.T) {
			candidates := []Candidate{queryCandidate(9, "exec.Run"), queryCandidate(9, "exec.Run"), queryCandidate(14, "exec.Run"), queryCandidate(9, "exec.Output")}
			for i, key := range []string{"weak", "a", "b", "c"} {
				candidates[i].StableKey = key
			}
			candidates[1].Confidence = .9
			before := []Candidate{queryCandidate(9, "exec.Run"), queryCandidate(9, "exec.Run"), queryCandidate(14, "exec.Run"), queryCandidate(9, "exec.Output")}
			for i := range before {
				before[i].StableKey = candidates[i].StableKey
				before[i].Confidence = candidates[i].Confidence
			}
			indexes, err := Retain(candidates, test.policy)
			require.NoError(t, err)
			require.Equal(t, test.want, indexes)
			result, err := Deduplicate(candidates, test.policy)
			require.NoError(t, err)
			if test.policy == RetentionFunctionFlowDedup {
				require.Equal(t, []Selection{{Index: 1, DuplicateChains: []string{"main.go:12:main → exec.go:14:Run"}}, {Index: 3}}, result)
			} else {
				require.Equal(t, []Selection{{Index: 1}, {Index: 2}, {Index: 3}}, result)
			}
			require.Equal(t, before, candidates)
		})
	}
}

// TestDescriptionsStayInsideRepresentative checks compact strings, no duplicate mappings or repeats.
func TestDescriptionsStayInsideRepresentative(t *testing.T) {
	candidates := []Candidate{queryCandidate(9, "exec.Run"), queryCandidate(20, "exec.Run"), queryCandidate(14, "exec.Run"), queryCandidate(14, "exec.Run")}
	candidates[0].Confidence = 1
	result, err := Deduplicate(candidates, RetentionFunctionFlowDedup)
	require.NoError(t, err)
	require.Equal(t, []Selection{{Index: 0, DuplicateChains: []string{
		"main.go:12:main → exec.go:14:Run", "main.go:12:main → exec.go:20:Run",
	}}}, result)
}

// TestUnknownFactsAndGroupsRemainIndependent checks fail-closed selection and caller boundaries.
func TestUnknownFactsAndGroupsRemainIndependent(t *testing.T) {
	for _, policy := range []RetentionPolicy{RetentionExactChainDedup, RetentionFunctionFlowDedup} {
		t.Run(string(policy), func(t *testing.T) {
			a, b := queryCandidate(9, "exec.Run"), queryCandidate(9, "exec.Run")
			a.GroupKey, b.GroupKey = "query-one", "query-two"
			got, err := Deduplicate([]Candidate{a, b, {}, {}}, policy)
			require.NoError(t, err)
			var indexes []int
			for _, selected := range got {
				indexes = append(indexes, selected.Index)
				require.Empty(t, selected.DuplicateChains)
			}
			require.ElementsMatch(t, []int{0, 1, 2, 3}, indexes)
		})
	}
	a := queryCandidate(9, "exec.Run")
	a.Chain.Nodes[0].Owner.ID = ""
	got, err := Deduplicate([]Candidate{a, a}, RetentionFunctionFlowDedup)
	require.NoError(t, err)
	require.Equal(t, []Selection{{Index: 0}, {Index: 1}}, got)
}

// TestRepresentativeRankingAndInputOrder checks confidence, shortest paths and stable tie breaks.
func TestRepresentativeRankingAndInputOrder(t *testing.T) {
	for _, test := range []struct {
		name       string
		confidence float64
		length     int
		stable     string
		want       int
	}{
		{"higher-confidence", .9, 99, "z", 1},
		{"shorter", .8, 1, "z", 1},
		{"stable", .8, 2, "a", 1},
		{"invalid-confidence", math.NaN(), 1, "a", 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			a, b := queryCandidate(9, "exec.Run"), queryCandidate(20, "exec.Run")
			a.PathLength, a.StableKey = 2, "b"
			b.Confidence, b.PathLength, b.StableKey = test.confidence, test.length, test.stable
			require.Equal(t, test.want == 1, PreferRepresentative(b, a))
			require.False(t, PreferRepresentative(a, a))
			got, err := Retain([]Candidate{a, b}, RetentionFunctionFlowDedup)
			require.NoError(t, err)
			require.Equal(t, []int{test.want}, got)
			reverse, err := Retain([]Candidate{b, a}, RetentionFunctionFlowDedup)
			require.NoError(t, err)
			require.Equal(t, []int{1 - test.want}, reverse)
		})
	}
}

// TestDetailedSelectionReusesOriginalPolicies checks metadata ownership for legacy algorithms.
func TestDetailedSelectionReusesOriginalPolicies(t *testing.T) {
	for _, policy := range []RetentionPolicy{RetentionSemanticDedup, RetentionNodeEdgeDedup, RetentionCoveredPathDedup} {
		t.Run(string(policy), func(t *testing.T) {
			a, b := queryCandidate(9, "exec.Run"), queryCandidate(14, "exec.Run")
			a.Nodes, b.Nodes = []string{"a", "b"}, []string{"a", "b"}
			a.Confidence = 1
			got, err := Deduplicate([]Candidate{a, b}, policy)
			require.NoError(t, err)
			require.Equal(t, []Selection{{Index: 0, DuplicateChains: []string{"main.go:12:main → exec.go:14:Run"}}}, got)
		})
	}
	got, err := Deduplicate(nil, RetentionPolicy("unsupported"))
	require.True(t, errors.Is(err, ErrUnsupportedPolicy))
	require.Nil(t, got)
	got, err = Deduplicate(nil, RetentionExactChainDedup)
	require.NoError(t, err)
	require.Empty(t, got)
}
