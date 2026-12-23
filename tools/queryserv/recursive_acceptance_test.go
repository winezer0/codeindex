package queryserv_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/ruleengine"
	"github.com/winezer0/codeindex/ruleengine/codematch"
	"github.com/winezer0/codeindex/ruleengine/evidencekind"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestRecursiveSourceAcceptance checks native and public queries over real indexed source.
func TestRecursiveSourceAcceptance(t *testing.T) {
	for _, sqlite := range []bool{false, true} {
		name := "memory"
		if sqlite {
			name = "sqlite_reopened"
		}
		t.Run(name, func(t *testing.T) {
			store, ids := recursiveFixture(t, sqlite)
			native, err := traverse.NewEngine(t.Context(), store)
			require.NoError(t, err)
			service, err := queryserv.NewService(store)
			require.NoError(t, err)
			for _, entry := range []string{"DirectEntry", "MutualEntry", "PlainEntry"} {
				result, err := native.QueryContext(t.Context(), traverse.QueryRequest{Starts: []string{ids[entry]}, Targets: []string{ids["Sink"]}, Policy: traverse.Policy{
					Profile: basetypes.FlowCall, ReturnMode: querypolicy.ReturnTopPaths, Budget: traverse.Budget{MaxDepth: 1024}}})
				require.NoError(t, err)
				t.Logf("native %s paths=%d reasons=%v edges=%d", entry, len(result.Paths), result.Truncation.Reasons, result.Stats.TraversedEdges)
				require.NotEmpty(t, result.Paths)
				expected := [][]string{{ids[entry], ids["Sink"]}}
				if entry == "DirectEntry" {
					expected = [][]string{{ids[entry], ids["Direct"], ids["Sink"]}, {ids[entry], ids["Direct"], ids["Direct"], ids["Sink"]}}
				}
				if entry == "MutualEntry" {
					expected = [][]string{
						{ids[entry], ids["First"], ids["Sink"]}, {ids[entry], ids["First"], ids["Second"], ids["Sink"]},
						{ids[entry], ids["First"], ids["Second"], ids["First"], ids["Sink"]},
						{ids[entry], ids["First"], ids["Second"], ids["First"], ids["Second"], ids["Sink"]}}
				}
				actual := make([][]string, len(result.Paths))
				for index, path := range result.Paths {
					actual[index] = path.Nodes
				}
				require.Equal(t, expected, actual)
				if entry == "PlainEntry" {
					require.False(t, result.Truncated)
				} else {
					require.Contains(t, result.Truncation.Reasons, graphquery.TruncationMaxNodeOccurrences)
				}
				for _, path := range result.Paths {
					assertOccurrenceLimit(t, path.Nodes, 2)
					require.Equal(t, ids["Sink"], path.Edges[len(path.Edges)-1].To)
				}
			}
			for _, profile := range []basetypes.FlowProfile{basetypes.FlowCall, basetypes.FlowTaint} {
				sourceID := ids["DirectEntry"]
				sinkID, unreachableID := ids["Sink"], ids["Unreachable"]
				if profile == basetypes.FlowTaint {
					sourceID = ids["DirectEntry.value"]
					sinkID, unreachableID = ids["Sink.value"], ids["Unreachable.value"]
				}
				for _, limit := range []int{1, 2, 3} {
					result, err := service.QueryFlowPaths(t.Context(), toolscontract.FlowPathRequest{SourceIDs: []string{sourceID}, TargetIDs: []string{sinkID, unreachableID},
						FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: profile, MaxDepth: 1024, Limit: 200, MaxNodeOccurrences: limit}})
					require.NoError(t, err)
					t.Logf("public %s limit=%d paths=%d states=%s/%s reasons=%v", profile, limit, len(result.Paths), result.Pairs[0].State, result.Pairs[1].State, result.TruncationReasons)
					require.Equal(t, limit, result.Budget.MaxNodeOccurrences)
					require.NotEmpty(t, result.Paths)
					require.Len(t, result.Paths, limit)
					require.Contains(t, result.TruncationReasons, graphquery.TruncationMaxNodeOccurrences)
					require.Equal(t, toolscontract.FlowPairFound, result.Pairs[0].State)
					require.Equal(t, toolscontract.FlowPairIncomplete, result.Pairs[1].State)
					for _, plan := range []chaindedup.Options{
						{Scheme: chaindedup.QueryExact}, {Scheme: chaindedup.QueryEntries}, {Scheme: chaindedup.QueryCovered},
						{Scheme: chaindedup.QueryFunctionFlow}, {Scheme: chaindedup.QueryNearbyLine},
						{Steps: []chaindedup.Step{}},
						{Steps: []chaindedup.Step{chaindedup.StepEntries, chaindedup.StepExact, chaindedup.StepCovered}},
						{Steps: []chaindedup.Step{chaindedup.StepEntries, chaindedup.StepExact, chaindedup.StepCovered, chaindedup.StepNearbyLine}},
					} {
						selected, err := service.QueryFlowPaths(t.Context(), toolscontract.FlowPathRequest{SourceIDs: []string{sourceID}, TargetIDs: []string{sinkID, unreachableID}, FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: profile, MaxDepth: 1024, Limit: 200, MaxNodeOccurrences: limit, ResultDedup: plan.Scheme, ResultDedupSteps: plan.Steps}})
						require.NoError(t, err)
						require.NotEmpty(t, selected.PathSelection)
						selected.PathSelection = nil
						selected.EffectiveOptions.ResultDedup = ""
						selected.EffectiveOptions.ResultDedupSteps = nil
						// Physical reads vary with the shared method-dispatch cache warming across queries.
						// The projection's exact statistics preservation is tested separately on one result.
						expected := result
						expected.Stats.ReadEdges = selected.Stats.ReadEdges
						require.Equal(t, expected, selected, "plan=%+v must preserve recursive evidence, budgets and incomplete negative results", plan)
					}
					for _, path := range result.Paths {
						assertOccurrenceLimit(t, path.NodeIDs, limit)
						require.Equal(t, sourceID, path.NodeIDs[0])
						require.Equal(t, sinkID, path.Edges[len(path.Edges)-1].To)
						if profile == basetypes.FlowTaint {
							require.NotEqual(t, toolscontract.FlowPathExecutionOnly, path.Classification)
						}
					}
				}
			}
		})
	}
}

// TestRecursiveRuleScanAcceptance keeps candidates while marking restricted execution incomplete.
func TestRecursiveRuleScanAcceptance(t *testing.T) {
	store, _ := recursiveFixture(t, false)
	root, err := testfixture.Path("others/recursive-flow")
	require.NoError(t, err)
	owner, err := queryserv.NewSession(queryserv.SessionConfig{Root: root, Source: store.(graph_store.ContextReadSessionProvider)})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, owner.Close()) })
	var rules []*rule.Rule
	for _, entry := range []string{"DirectEntry", "PlainEntry"} {
		rules = append(rules, &rule.Rule{ID: entry, Name: entry, Description: "recursive query acceptance", Severity: rule.SeverityHigh,
			Category: rule.CategoryCommandInjection, ConfirmationKind: evidencekind.Call, Locate: rule.LocateNode, Mode: rule.ModeCF,
			Sources: []string{entry}, Sinks: []string{"Sink"}})
	}
	result := ruleengine.Scan(t.Context(), ruleengine.Request{Session: owner, Code: codematch.Request{Root: root, Rules: rules},
		Options: toolscontract.FlowQueryOptions{MaxDepth: 1024, Limit: 200}})
	require.Len(t, result.Rules, 2)
	for index, outcome := range result.Rules {
		require.NotNil(t, outcome.Node)
		counts := []int{2, 1}
		require.Len(t, outcome.Node.Candidates.Items, counts[index])
		require.Equal(t, index == 0, outcome.Incomplete)
		if index == 0 {
			require.Contains(t, outcome.Node.Pair.TruncationReasons, graphquery.TruncationMaxNodeOccurrences)
		} else {
			require.NoError(t, outcome.Error)
		}
		t.Logf("RuleScan %s candidates=%d incomplete=%t", rules[index].ID, len(outcome.Node.Candidates.Items), outcome.Incomplete)
	}
}

// assertOccurrenceLimit checks complete canonical identity counts within one path.
func assertOccurrenceLimit(t *testing.T, ids []string, limit int) {
	t.Helper()
	counts := map[string]int{}
	for _, id := range ids {
		counts[id]++
		require.LessOrEqual(t, counts[id], limit)
	}
}
