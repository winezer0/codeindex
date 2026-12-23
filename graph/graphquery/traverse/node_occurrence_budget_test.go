package traverse

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestNodeOccurrenceBudget bounds recursive expansion and keeps real exit edges.
func TestNodeOccurrenceBudget(t *testing.T) {
	for _, profile := range []basetypes.FlowProfile{basetypes.FlowCall, basetypes.FlowTaint} {
		for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse, querypolicy.DirectionBidirectional} {
			for _, limit := range []int{0, 1, 3} {
				t.Run(string(profile)+"/"+string(direction)+"/"+strconv.Itoa(limit), func(t *testing.T) {
					graph, ids := occurrenceGraph(t, profile, [][2]string{{"main", "run"}, {"run", "run"}, {"run", "sink"}})
					starts, targets := []string{ids["main"]}, []string{ids["sink"]}
					if direction == querypolicy.DirectionReverse {
						starts, targets = targets, starts
					}
					result, err := newEngine(graph).QueryContext(t.Context(), QueryRequest{Starts: starts, Targets: targets, Direction: direction,
						Policy: Policy{Profile: profile, Projection: querypolicy.ProjectionPersistedOnly, ReturnMode: querypolicy.ReturnTopPaths,
							Budget: Budget{MaxDepth: 1024, MaxContextDepth: 32, MaxNodeOccurrences: limit}}})
					require.NoError(t, err)
					effective := limit
					if effective == 0 {
						effective = 2
					}
					want := []string{}
					// Reverse call traversal already stops identical invocation states earlier.
					bounded := direction != querypolicy.DirectionReverse || profile == basetypes.FlowTaint
					if !bounded {
						effective = 1
					}
					for count := 1; count <= effective; count++ {
						want = append(want, "main -> "+strings.Repeat("run -> ", count)+"sink")
					}
					require.Equal(t, want, occurrenceDescriptions(result.Paths, ids))
					require.Equal(t, bounded, result.Truncated)
					if bounded {
						require.Equal(t, []string{graphquery.TruncationMaxNodeOccurrences}, result.Truncation.Reasons)
						require.Contains(t, result.Gaps, QueryGap{Code: graphquery.TruncationMaxNodeOccurrences, Scope: analysiscontract.GapScopeQuery, Truncated: true})
					}
				})
			}
		}
	}
}

// TestNodeOccurrenceMutualRecursion preserves exits from both members of a cycle.
func TestNodeOccurrenceMutualRecursion(t *testing.T) {
	graph, ids := occurrenceGraph(t, basetypes.FlowCall, [][2]string{{"main", "a"}, {"a", "b"}, {"b", "a"}, {"a", "sink"}, {"b", "sink"}})
	result, err := newEngine(graph).QueryContext(t.Context(), QueryRequest{Starts: []string{ids["main"]}, Targets: []string{ids["sink"]},
		Policy: Policy{Profile: basetypes.FlowCall, Projection: querypolicy.ProjectionPersistedOnly, ReturnMode: querypolicy.ReturnTopPaths, Budget: Budget{MaxDepth: 1024}}})
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"main -> a -> sink", "main -> a -> b -> sink", "main -> a -> b -> a -> sink", "main -> a -> b -> a -> b -> sink"}, occurrenceDescriptions(result.Paths, ids))
	require.Equal(t, []string{graphquery.TruncationMaxNodeOccurrences}, result.Truncation.Reasons)
}

// TestNodeOccurrencesArePathLocal keeps separate branches reaching the same node.
func TestNodeOccurrencesArePathLocal(t *testing.T) {
	graph, ids := occurrenceGraph(t, basetypes.FlowCall, [][2]string{{"main", "left"}, {"main", "right"}, {"left", "shared"}, {"right", "shared"}, {"shared", "sink"}})
	result, err := newEngine(graph).QueryContext(t.Context(), QueryRequest{Starts: []string{ids["main"]}, Targets: []string{ids["sink"]},
		Policy: Policy{Profile: basetypes.FlowCall, Projection: querypolicy.ProjectionPersistedOnly, ReturnMode: querypolicy.ReturnTopPaths, Budget: Budget{MaxNodeOccurrences: 1}}})
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"main -> left -> shared -> sink", "main -> right -> shared -> sink"}, occurrenceDescriptions(result.Paths, ids))
	require.False(t, result.Truncated)
}

// TestNodeOccurrenceReverseExpansion exercises the incoming-edge path with no source constraint.
func TestNodeOccurrenceReverseExpansion(t *testing.T) {
	state := initialPathStates([]string{"sink"})[0]
	state.path.Nodes = []string{"sink", "run", "run"}
	state.node = "run"
	edges := []*basetypes.Edge{{From: "run", To: "run", Kind: basetypes.EdgeReturnsTo, SourceFile: "flow.go", Line: 4},
		{From: "source", To: "run", Kind: basetypes.EdgeValueFlow}}
	result := QueryResult{}
	next := nextPathStates(state, edges, true, Policy{Profile: basetypes.FlowTaint}, &result)
	require.Len(t, next, 1)
	require.Equal(t, "source", next[0].node)
	require.Equal(t, []string{graphquery.TruncationMaxNodeOccurrences}, result.Stats.TruncationReasons)
}

// TestNodeOccurrenceCounting checks exact identity, defaults, and empty paths.
func TestNodeOccurrenceCounting(t *testing.T) {
	for _, test := range []struct {
		name  string
		nodes []string
		next  string
		limit int
		want  bool
	}{
		{"empty", nil, "a", 1, false},
		{"first repeat", []string{"a"}, "a", 0, false},
		{"default", []string{"a", "b", "a"}, "a", 0, true},
		{"negative default", []string{"a", "a"}, "a", -1, true},
		{"explicit one", []string{"a"}, "a", 1, true},
		{"explicit three", []string{"a", "a"}, "a", 3, false},
		{"distinct IDs", []string{"scope1/a", "scope1/a"}, "scope2/a", 2, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.want, exceedsNodeOccurrenceBudget(test.nodes, test.next, test.limit))
		})
	}
}

// occurrenceGraph creates exact callable identities and positioned recursive edges.
func occurrenceGraph(t *testing.T, profile basetypes.FlowProfile, pairs [][2]string) (*graph_memory.Graph, map[string]string) {
	t.Helper()
	graph := graph_memory.New()
	scopeID, err := scope.BuildScopeID("recursion", "recursion", ".")
	require.NoError(t, err)
	ids := map[string]string{}
	for _, pair := range pairs {
		for _, name := range pair {
			if ids[name] != "" {
				continue
			}
			node := &basetypes.Node{Name: name, Kind: basetypes.KindFunction, ScopeID: scopeID, Language: "go", WorkspaceID: "recursion", RepoPrefix: "recursion", ProjectID: "."}
			node.InitNodeID()
			ids[name] = node.ID
			require.NoError(t, graph.AddNodeContext(t.Context(), node))
		}
	}
	for index, pair := range pairs {
		kind := basetypes.EdgeCalls
		if profile == basetypes.FlowTaint && pair[1] == "sink" {
			kind = basetypes.EdgeValueFlow
		}
		require.NoError(t, graph.AddEdgeContext(t.Context(), &basetypes.Edge{From: ids[pair[0]], To: ids[pair[1]], Kind: kind,
			SourceFile: "recursion.go", Line: index + 1, SourceCol: 1, Origin: basetypes.OriginASTInferred}))
	}
	return graph, ids
}

// occurrenceDescriptions renders exact returned paths for readable full-chain assertions.
func occurrenceDescriptions(paths []Path, ids map[string]string) []string {
	names := map[string]string{}
	for name, id := range ids {
		names[id] = name
	}
	result := []string{}
	for _, path := range paths {
		parts := make([]string, len(path.Nodes))
		for index, id := range path.Nodes {
			parts[index] = names[id]
		}
		result = append(result, strings.Join(parts, " -> "))
	}
	return result
}
