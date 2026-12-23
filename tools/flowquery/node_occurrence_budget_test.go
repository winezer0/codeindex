package flowquery

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestNodeOccurrenceBudgetMapping keeps requested and effective limits consistent.
func TestNodeOccurrenceBudgetMapping(t *testing.T) {
	for _, profile := range []basetypes.FlowProfile{basetypes.FlowCall, basetypes.FlowTaint, basetypes.FlowData} {
		for _, limit := range []int{0, 1, 3} {
			request := toolscontract.FlowPathRequest{FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: profile, MaxNodeOccurrences: limit}}
			policy := CompilePolicy(request)
			want := limit
			if want == 0 {
				want = 2
			}
			require.Equal(t, want, policy.Budget.MaxNodeOccurrences)
			require.Equal(t, want, projectBudget(policy.Budget).MaxNodeOccurrences)
			require.Equal(t, want, effectiveOptions(request.FlowQueryOptions, policy).MaxNodeOccurrences)
		}
	}
}

// TestServiceNodeOccurrenceBudget preserves exits and reports incomplete negative pairs.
func TestServiceNodeOccurrenceBudget(t *testing.T) {
	scopeID, err := scope.BuildScopeID("recursion", "recursion", ".")
	require.NoError(t, err)
	graph := graph_memory.New()
	ids := map[string]string{}
	for _, name := range []string{"source", "run", "sink", "unreachable"} {
		node := &basetypes.Node{Name: name, Kind: basetypes.KindFunction, ScopeID: scopeID, WorkspaceID: "recursion", RepoPrefix: "recursion", ProjectID: ".", Language: "go"}
		node.InitNodeID()
		ids[name] = node.ID
		require.NoError(t, graph.AddNodeContext(t.Context(), node))
	}
	for index, pair := range [][2]string{{"source", "run"}, {"run", "run"}, {"run", "sink"}} {
		kind := basetypes.EdgeCalls
		if pair[1] == "sink" {
			kind = basetypes.EdgeValueFlow
		}
		require.NoError(t, graph.AddEdgeContext(t.Context(), &basetypes.Edge{From: ids[pair[0]], To: ids[pair[1]], Kind: kind, Origin: basetypes.OriginASTInferred, SourceFile: "recursion.go", Line: index + 1, SourceCol: 1}))
	}
	engine, err := traverse.NewEngine(t.Context(), graph)
	require.NoError(t, err)
	service, err := New(graph, func(_ context.Context) (graphquery.TraversalQuery, error) { return engine, nil })
	require.NoError(t, err)
	for _, limit := range []int{0, 1, 3} {
		result, err := service.Query(t.Context(), toolscontract.FlowPathRequest{SourceIDs: []string{ids["source"]}, TargetIDs: []string{ids["sink"], ids["unreachable"]},
			FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint, MaxDepth: 64, Limit: 100, MaxNodeOccurrences: limit}})
		require.NoError(t, err)
		want := limit
		if want == 0 {
			want = 2
		}
		require.Equal(t, want, result.Budget.MaxNodeOccurrences)
		require.Len(t, result.Paths, want)
		for index, path := range result.Paths {
			expected := []string{ids["source"]}
			for count := 0; count <= index; count++ {
				expected = append(expected, ids["run"])
			}
			expected = append(expected, ids["sink"])
			require.Equal(t, expected, path.NodeIDs)
		}
		require.True(t, result.Truncated)
		require.Equal(t, graphquery.TruncationMaxNodeOccurrences, result.TruncationReason)
		require.Equal(t, toolscontract.FlowPairFound, result.Pairs[0].State)
		require.Equal(t, toolscontract.FlowPairIncomplete, result.Pairs[1].State)
	}
}
