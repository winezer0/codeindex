package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
)

// TestRestyContent checks native model selection, content provenance and persisted graph equality.
// This core invocation-isolation regression also runs in short mode.
func TestRestyContent(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store, reopen := callableParameterStore(t, backend)
			options := pipeline.FullValueFlowOptions()
			cfg := DefaultConfig()
			cfg.ParserOptions = options
			registry := tsmgr.NewRegistry()
			registry.RegisterAllWithOptions(options)
			idx, err := indexer.New(store, registry, cfg, nil)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, idx.Close()) })
			indexed, err := idx.IndexCtx(t.Context(), otherFixturePath("full-value-flow/external-http/resty"))
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles, "%+v", indexed.Errors)
			nodes := graph_testutil.AllNodes(t, t.Context(), store)
			edges := graph_testutil.AllEdges(t, t.Context(), store)
			before := assertRestyQueries(t, store)
			for _, edge := range edges {
				if edge.Meta[basetypes.MetaContentModel] == "go.resty.v2.response" && edge.Kind == basetypes.EdgeReturnsTo {
					fact := basetypes.DataflowFactFromEdge(edge)
					require.True(t, fact.HasReturnIndex)
					require.Equal(t, 0, fact.ReturnIndex)
				}
			}
			require.NoError(t, idx.Close())
			store = reopen()
			require.ElementsMatch(t, nodes, graph_testutil.AllNodes(t, t.Context(), store))
			require.ElementsMatch(t, edges, graph_testutil.AllEdges(t, t.Context(), store))
			require.Equal(t, before, assertRestyQueries(t, store))
		})
	}
}

// assertRestyQueries checks exact sources, instance isolation and unknown semantics in both directions.
func assertRestyQueries(t *testing.T, store graph_store.Store) map[string]any {
	t.Helper()
	nodes := graph_testutil.AllNodes(t, t.Context(), store)
	edges := graph_testutil.AllEdges(t, t.Context(), store)
	engine, err := traverse.NewEngine(t.Context(), store)
	require.NoError(t, err)
	for _, test := range []httpSourceCase{{"RestyBody", "Get", "bodyOut"}, {"RestyString", "Post", "stringOut"}, {"RestyRaw", "Execute", "rawOut"}} {
		assertHTTPSourceCase(t, engine, nodes, edges, test)
	}
	recorded := map[string]any{}
	for _, test := range []struct {
		source, target      string
		parameter, positive bool
	}{
		{"bodyInput", "bodyOut", true, false}, {"stringInput", "stringOut", true, false},
		{"rawInput", "rawOut", true, false}, {"firstResponse", "isolatedOut", false, false},
		{"secondResponse", "isolatedOut", false, true}, {"unknownInput", "unknownOut", true, true},
		{"hookInput", "hookOut", true, true},
		{"transportInput", "transportOut", true, true}, {"dynamicInput", "dynamicOut", true, true},
		{"returnInput", "returnOut", true, true}, {"retryInput", "retryOut", true, true},
		// Incomplete receiver state and uncovered return slots retain opaque candidates with gaps.
		{"failureInput", "failureOut", true, true}, {"orderInput", "beforeOut", true, false},
		{"orderInput", "afterOut", true, true}, {"isolationInput", "cleanOut", true, false},
		{"unknownURL", "unknownClientOut", true, true}, {"overwriteInput", "overwriteOut", true, true},
		{"beforeInput", "beforeHookOut", true, true}, {"requestInput", "requestOut", true, true},
		{"failureInput", "readError", true, true}, {"localInput", "localOut", true, true},
		{"branchInput", "branchOut", true, true},
	} {
		source := languageBaselineEndpoint(t, nodes, test.source, test.parameter)
		target := languageBaselineEndpoint(t, nodes, test.target, false)
		for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
			request := graphquery.QueryRequest{Starts: []string{source.ID}, Targets: []string{target.ID}, Direction: direction,
				Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true, Scope: querypolicy.GraphScope{ScopeID: source.ScopeID}}}
			if direction == querypolicy.DirectionReverse {
				request.Starts, request.Targets = request.Targets, request.Starts
			}
			result, err := engine.QueryContext(t.Context(), request)
			require.NoError(t, err)
			assert.Equal(t, test.positive, len(result.Paths) > 0, "%s/%s", test.source+":"+test.target, direction)
			require.False(t, result.Truncated)
			recorded[test.source+":"+test.target+":"+string(direction)] = []any{result.Paths, result.Gaps, result.BoundaryPaths}
			if test.parameter && test.positive {
				for _, path := range result.Paths {
					require.Equal(t, basetypes.ValueProofCandidate, path.ValueProof)
				}
				found := false
				owner := ""
				for _, edge := range edges {
					if edge.From == source.ID && edge.Kind == basetypes.EdgeParamOf {
						owner = edge.To
					}
				}
				for _, gap := range result.Gaps {
					if gap.Code != basetypes.GapOpaqueValueFlow {
						continue
					}
					if gap.Diagnostic == nil {
						found = found || gap.BreakpointNodeID != ""
						continue
					}
					if gap.Diagnostic != nil {
						diagnostic := gap.Diagnostic
						found = found || diagnostic.Symbol == owner && diagnostic.FilePath == source.FilePath && diagnostic.NodeID != "" && diagnostic.Line > 0 && diagnostic.Column > 0
					}
				}
				require.True(t, found)
			}
		}
	}
	return recorded
}
