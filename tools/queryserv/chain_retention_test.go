package queryserv_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestChainRetentionPreservesRecursiveQuery verifies post-query selection over real indexed facts.
// This small Memory/SQLite regression remains in short mode to protect recursion and evidence semantics.
func TestChainRetentionPreservesRecursiveQuery(t *testing.T) {
	for _, sqlite := range []bool{false, true} {
		t.Run(fmt.Sprintf("sqlite=%t", sqlite), func(t *testing.T) {
			store, ids := recursiveFixture(t, sqlite)
			root, err := testfixture.Path("others/recursive-flow")
			require.NoError(t, err)
			owner, err := queryserv.NewSession(queryserv.SessionConfig{Root: root, Source: store.(graph_store.ContextReadSessionProvider)})
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, owner.Close()) })
			require.NoError(t, owner.WithService(t.Context(), func(service *queryserv.Service) error {
				for _, test := range retentionQueries(ids) {
					t.Run(test.name, func(t *testing.T) { assertRetainedQuery(t, service, test) })
				}
				return nil
			}))
		})
	}
}

type retentionQuery struct {
	name          string
	request       toolscontract.FlowPathRequest
	wantTruncated bool
}

// retentionQueries covers both recursion shapes and profiles with identical occurrence limits.
func retentionQueries(ids map[string]string) []retentionQuery {
	var tests []retentionQuery
	for _, profile := range []basetypes.FlowProfile{basetypes.FlowCall, basetypes.FlowTaint} {
		for _, entry := range []string{"DirectEntry", "MutualEntry"} {
			for _, limit := range []int{1, 2, 3} {
				suffix := ""
				if profile == basetypes.FlowTaint {
					suffix = ".value"
				}
				tests = append(tests, retentionQuery{
					name: fmt.Sprintf("%s/%s/limit=%d", profile, entry, limit),
					// Existing invocation-state cycle prevention reaches a fixed point before this budget.
					wantTruncated: !(profile == basetypes.FlowTaint && entry == "MutualEntry" && limit >= 2),
					request: toolscontract.FlowPathRequest{
						SourceIDs: []string{ids[entry+suffix]},
						TargetIDs: []string{ids["Sink"+suffix], ids["Unreachable"+suffix]},
						FlowQueryOptions: toolscontract.FlowQueryOptions{
							Profile: profile, MaxDepth: 1024, MaxNodeOccurrences: limit, Limit: 200,
						},
					},
				})
			}
		}
	}
	return tests
}

// assertRetainedQuery preserves the complete original response and a subsequent identical query.
func assertRetainedQuery(t *testing.T, service *queryserv.Service, test retentionQuery) {
	t.Helper()
	request := test.request
	result, err := service.QueryFlowPaths(t.Context(), request)
	require.NoError(t, err)
	t.Logf("profile=%s limit=%d paths=%d truncated=%t reasons=%v pairs=%s/%s", request.Profile, request.MaxNodeOccurrences, len(result.Paths), result.Truncated, result.TruncationReasons, result.Pairs[0].State, result.Pairs[1].State)
	require.NotEmpty(t, result.Paths)
	require.Equal(t, test.wantTruncated, result.Truncated)
	require.Equal(t, request.MaxNodeOccurrences, result.Budget.MaxNodeOccurrences)
	require.Equal(t, request.MaxNodeOccurrences, result.EffectiveOptions.MaxNodeOccurrences)
	require.Equal(t, toolscontract.FlowPairFound, result.Pairs[0].State)
	if test.wantTruncated {
		require.Equal(t, toolscontract.FlowPairIncomplete, result.Pairs[1].State)
		require.Contains(t, result.TruncationReasons, graphquery.TruncationMaxNodeOccurrences)
	} else {
		require.Equal(t, toolscontract.FlowPairNoPath, result.Pairs[1].State)
		require.Empty(t, result.TruncationReasons)
	}
	before, err := json.Marshal(result)
	require.NoError(t, err)
	candidates := make([]chaindedup.Candidate, len(result.Paths))
	for index, path := range result.Paths {
		candidates[index] = retentionCandidate(t, service, result.SnapshotIdentity, path)
	}
	for _, policy := range []chaindedup.RetentionPolicy{
		chaindedup.RetentionSemanticDedup, chaindedup.RetentionNodeEdgeDedup,
		chaindedup.RetentionCoveredPathDedup, chaindedup.RetentionHighestConfidence,
		chaindedup.RetentionExactChainDedup, chaindedup.RetentionFunctionFlowDedup,
	} {
		selected, err := chaindedup.Deduplicate(candidates, policy)
		require.NoError(t, err)
		require.NotEmpty(t, selected)
		for _, selection := range selected {
			path := result.Paths[selection.Index]
			assertOccurrenceLimit(t, path.NodeIDs, request.MaxNodeOccurrences)
			require.Equal(t, request.TargetIDs[0], path.Edges[len(path.Edges)-1].To)
		}
		if request.Profile == basetypes.FlowCall && (policy == chaindedup.RetentionExactChainDedup || policy == chaindedup.RetentionFunctionFlowDedup) {
			require.Len(t, selected, len(result.Paths), "explicit recursive function occurrences must stay distinct")
		}
		if policy == chaindedup.RetentionHighestConfidence {
			require.Len(t, selected, 1)
		}
	}
	after, err := json.Marshal(result)
	require.NoError(t, err)
	require.Equal(t, before, after, "selection must not rewrite budgets, diagnostics, pair references or evidence")
	repeated, err := service.QueryFlowPaths(t.Context(), request)
	require.NoError(t, err)
	require.Equal(t, result, repeated, "selection cannot change later traversal or cached query semantics")
	t.Logf("paths=%d node_occurrences=%d incomplete=%s", len(result.Paths), result.Budget.MaxNodeOccurrences, result.Pairs[1].State)
}

// retentionCandidate supplies original identities and isolates incompatible evidence classifications.
func retentionCandidate(t *testing.T, service *queryserv.Service, snapshot string, path toolscontract.GraphPath) chaindedup.Candidate {
	t.Helper()
	facts, err := service.QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: path, ExpectedSnapshotIdentity: snapshot})
	require.NoError(t, err)
	require.Equal(t, snapshot, facts.SnapshotIdentity)
	candidate := chaindedup.Candidate{Nodes: path.NodeIDs, Confidence: path.Confidence, State: path.State,
		GroupKey: path.Classification + "\x00" + path.State, StableKey: path.ID, Chain: facts.Chain}
	for _, edge := range path.Edges {
		identity, err := edge.EvidenceIdentity()
		require.NoError(t, err)
		candidate.Edges = append(candidate.Edges, string(edge.Kind))
		candidate.Relations = append(candidate.Relations, chaindedup.Relation{Identity: identity, Origin: edge.Origin, State: edge.ResolutionState})
	}
	if len(facts.Chain.Nodes) > 0 {
		require.NotEmpty(t, chainfuncsflow.ExactKey(facts.Chain))
	}
	return candidate
}
