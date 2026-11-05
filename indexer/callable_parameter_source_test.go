package indexer_test

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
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

// TestCallableParameterSourceCandidates checks actual parser-to-parameter facts on both stores.
func TestCallableParameterSourceCandidates(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping actual source indexing callback parameter integration in short mode")
	}
	fixtures := []struct {
		language string
		line     int
	}{
		{"python", 119}, {"javascript", 21}, {"typescript", 22},
		{"php", 26}, {"java", 16}, {"csharp", 16},
		{"cpp", 15}, {"rust", 15},
		{"kotlin", 15}, {"c", 10}, {"go", 8},
	}
	for _, fixture := range fixtures {
		for _, backend := range []string{"memory", "sqlite"} {
			t.Run(fixture.language+"/"+backend, func(t *testing.T) {
				store, snapshot := callableParameterStore(t, backend)
				options := pipeline.FullValueFlowOptions()
				cfg := DefaultConfig()
				cfg.ParserOptions = options
				registry := tsmgr.NewRegistry()
				registry.RegisterAllWithOptions(options)
				idx, err := indexer.New(store, registry, cfg, nil)
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, idx.Close()) })
				result, err := idx.IndexCtx(t.Context(), otherFixturePath("full-value-flow/"+fixture.language))
				require.NoError(t, err)
				require.Empty(t, result.FailedFiles)
				var caller, closure *basetypes.Node
				for _, node := range graph_testutil.AllNodes(t, t.Context(), store) {
					if (node.Kind == basetypes.KindFunction || node.Kind == basetypes.KindMethod) && node.Name == "invoke_callback" {
						caller = node
					}
					if node.Kind == basetypes.KindClosure && node.StartLine == fixture.line || fixture.language == "c" && node.Kind == basetypes.KindFunction && node.Name == "callback_identity" && node.StartLine == fixture.line {
						closure = node
					}
				}
				require.NotNil(t, caller)
				require.NotNil(t, closure)
				var calls []*basetypes.Edge
				for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
					if edge.Kind == basetypes.EdgeCalls && edge.From == caller.ID {
						calls = append(calls, edge)
					}
				}
				require.Len(t, calls, 1)
				call := calls[0]
				diagnosticNodes := graph_testutil.AllNodes(t, t.Context(), store)
				diagnosticEdges := graph_testutil.AllEdges(t, t.Context(), store)
				t.Cleanup(func() {
					if !t.Failed() {
						return
					}
					for _, node := range diagnosticNodes {
						if node.Kind == basetypes.KindFile || node.Kind == basetypes.KindClosure || node.Name == "selected" || node.Name == "$selected" || node.Name == "callback" || node.Name == "$callback" {
							data, err := json.Marshal(node)
							require.NoError(t, err)
							t.Logf("CALLBACK_NODE %s", data)
						}
					}
					for _, edge := range diagnosticEdges {
						if edge.To == caller.ID || edge.From == caller.ID || edge.Kind == basetypes.EdgeArgOf {
							data, err := json.Marshal(edge)
							require.NoError(t, err)
							t.Logf("CALLBACK_EDGE %s", data)
						}
					}
				})
				require.True(t, basetypes.IsUnresolvedTarget(call.To))
				require.Equal(t, basetypes.RefContextCallback, call.Meta[basetypes.MetaRefContext])
				candidates, err := basetypes.DecodeCandidateEvidence(call.Meta[basetypes.MetaCandidateEvidence])
				require.NoError(t, err)
				var candidateIDs []string
				for _, candidate := range candidates {
					candidateIDs = append(candidateIDs, candidate.CandidateID)
				}
				require.Contains(t, candidateIDs, closure.ID)
				expected := 2
				if fixture.language == "c" {
					expected = 1
				}
				require.Len(t, candidates, expected, "%+v", call)
				assertCallableParameterQueries(t, store, caller, closure)
				assertCallableParameterIsolation(t, store)
				if len(candidates) > 1 {
					assertCallableParameterBudget(t, store)
				}
				nodesBefore := graph_testutil.AllNodes(t, t.Context(), store)
				edgesBefore := graph_testutil.AllEdges(t, t.Context(), store)
				store = snapshot()
				require.ElementsMatch(t, nodesBefore, graph_testutil.AllNodes(t, t.Context(), store))
				require.ElementsMatch(t, edgesBefore, graph_testutil.AllEdges(t, t.Context(), store))
				t.Run("snapshot", func(t *testing.T) {
					assertCallableParameterQueries(t, store, caller, closure)
					assertCallableParameterIsolation(t, store)
					if len(candidates) > 1 {
						assertCallableParameterBudget(t, store)
					}
				})
			})
		}
	}
}

// assertCallableParameterBudget preserves explicit incompleteness when actual callback targets exceed the query limit.
func assertCallableParameterBudget(t *testing.T, store graph_store.Store) {
	t.Helper()
	nodes := graph_testutil.AllNodes(t, t.Context(), store)
	source := languageBaselineEndpoint(t, nodes, "callback_parameterInput", true)
	target := languageBaselineEndpoint(t, nodes, "callback_parameterOut", false)
	engine, err := traverse.NewEngine(t.Context(), store)
	require.NoError(t, err)
	for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
		request := graphquery.QueryRequest{Starts: []string{source.ID}, Targets: []string{target.ID}, Direction: direction,
			Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true, Scope: querypolicy.GraphScope{ScopeID: source.ScopeID},
				Budget: querypolicy.Budget{MaxNodes: 256, MaxEdges: 512, MaxDepth: 16, MaxPaths: 32, MaxStates: 1024, MaxCandidates: 1}}}
		if direction == querypolicy.DirectionReverse {
			request.Starts, request.Targets = request.Targets, request.Starts
		}
		result, err := engine.QueryContext(t.Context(), request)
		require.NoError(t, err)
		recordCallableParameterQuery(t, "budget", request, result)
		require.Empty(t, result.Paths)
		require.True(t, result.Truncated)
		require.Contains(t, result.Truncation.Reasons, graphquery.TruncationMaxCandidates)
		found := false
		for _, gap := range result.Gaps {
			if gap.Code == graphquery.TruncationMaxCandidates {
				found = true
				require.True(t, gap.Truncated)
				require.Equal(t, 2, gap.LowerBound)
			}
			require.NotEqual(t, graphquery.GapNoPath, gap.Code)
		}
		require.True(t, found)
	}
}

// callableParameterStore snapshots Memory and reopens actual SQLite files with the same facts.
func callableParameterStore(t *testing.T, backend string) (graph_store.Store, func() graph_store.Store) {
	t.Helper()
	if backend == "memory" {
		store := graph_memory.New()
		return store, func() graph_store.Store {
			cloned, err := store.CloneContext(t.Context())
			require.NoError(t, err)
			return cloned
		}
	}
	path := filepath.Join(t.TempDir(), "callback.sqlite")
	store, err := graph_sqlite.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	return store, func() graph_store.Store {
		require.NoError(t, store.Close())
		store, err = graph_sqlite.Open(path)
		require.NoError(t, err)
		return store
	}
}

// assertCallableParameterIsolation prevents returning through a different outer invocation.
func assertCallableParameterIsolation(t *testing.T, store graph_store.Store) {
	t.Helper()
	nodes := graph_testutil.AllNodes(t, t.Context(), store)
	source := languageBaselineEndpoint(t, nodes, "callback_parameter_isolatedInput", true)
	target := languageBaselineEndpoint(t, nodes, "callback_parameter_isolatedOut", false)
	engine, err := traverse.NewEngine(t.Context(), store)
	require.NoError(t, err)
	for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
		request := graphquery.QueryRequest{Starts: []string{source.ID}, Targets: []string{target.ID}, Direction: direction,
			Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true, Scope: querypolicy.GraphScope{ScopeID: source.ScopeID},
				Budget: querypolicy.Budget{MaxNodes: 256, MaxEdges: 512, MaxDepth: 16, MaxPaths: 32, MaxStates: 1024, MaxCandidates: 64}}}
		if direction == querypolicy.DirectionReverse {
			request.Starts, request.Targets = request.Targets, request.Starts
		}
		result, err := engine.QueryContext(t.Context(), request)
		require.NoError(t, err)
		recordCallableParameterQuery(t, "isolated", request, result)
		require.Empty(t, result.Paths, "%s: unrelated callback invocation leaked a return", direction)
		require.NotEmpty(t, result.Gaps, "uncertain callback boundaries must remain visible")
	}
}

// assertCallableParameterQueries checks candidate call reachability and explicit taint incompleteness.
func assertCallableParameterQueries(t *testing.T, store graph_store.Store, caller, closure *basetypes.Node) {
	t.Helper()
	engine, err := traverse.NewEngine(t.Context(), store)
	require.NoError(t, err)
	for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
		request := graphquery.QueryRequest{Starts: []string{caller.ID}, Targets: []string{closure.ID}, Direction: direction,
			Policy: querypolicy.Policy{Profile: basetypes.FlowCall, IncludePotentialCandidates: true,
				Scope: querypolicy.GraphScope{ScopeID: caller.ScopeID}, Budget: querypolicy.Budget{MaxNodes: 256, MaxEdges: 512, MaxDepth: 16, MaxPaths: 32, MaxStates: 1024, MaxCandidates: 64}}}
		if direction == querypolicy.DirectionReverse {
			request.Starts, request.Targets = request.Targets, request.Starts
		}
		result, err := engine.QueryContext(t.Context(), request)
		require.NoError(t, err)
		recordCallableParameterQuery(t, "call", request, result)
		require.Len(t, result.Paths, 1, "%s: %+v", direction, result)
		require.Equal(t, []string{caller.ID, closure.ID}, result.Paths[0].Nodes)
		require.Equal(t, true, result.Paths[0].Edges[0].Meta[basetypes.MetaQueryCandidateBranch])
	}
	nodes := graph_testutil.AllNodes(t, t.Context(), store)
	source := languageBaselineEndpoint(t, nodes, "callback_parameterInput", true)
	target := languageBaselineEndpoint(t, nodes, "callback_parameterOut", false)
	request := graphquery.QueryRequest{Starts: []string{source.ID}, Targets: []string{target.ID},
		Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true, Scope: querypolicy.GraphScope{ScopeID: source.ScopeID},
			Budget: querypolicy.Budget{MaxNodes: 256, MaxEdges: 512, MaxDepth: 16, MaxPaths: 32, MaxStates: 1024, MaxCandidates: 64}}}
	for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
		request.Direction = direction
		if direction == querypolicy.DirectionReverse {
			request.Starts, request.Targets = request.Targets, request.Starts
		}
		result, err := engine.QueryContext(t.Context(), request)
		require.NoError(t, err)
		recordCallableParameterQuery(t, "taint", request, result)
		var codes []string
		for _, gap := range result.Gaps {
			codes = append(codes, gap.Code)
		}
		require.Contains(t, codes, basetypes.GapCallbackContextUnsupported, "%s: %+v", direction, result)
		if len(result.Paths) == 0 {
			for _, node := range nodes {
				if node.Name == "value" || node.ID == caller.ID || node.ID == closure.ID {
					edges, readErr := engine.View().OutgoingContext(t.Context(), node.ID, request.Policy)
					require.NoError(t, readErr)
					for _, edge := range edges {
						data, encodeErr := json.Marshal(edge)
						require.NoError(t, encodeErr)
						t.Logf("CALLBACK_VIEW %s", data)
					}
				}
			}
		}
		require.NotEmpty(t, result.Paths, "%s: %+v", direction, result)
		boundPath := false
		for _, path := range result.Paths {
			argument, returned := false, false
			for _, edge := range path.Edges {
				if edge.Meta[basetypes.MetaQueryCallbackContext] != true || edge.Meta[basetypes.MetaCalleeTarget] != closure.ID {
					continue
				}
				argument = argument || edge.Kind == basetypes.EdgeArgOf
				returned = returned || edge.Kind == basetypes.EdgeReturnsTo
			}
			boundPath = boundPath || argument && returned
		}
		require.True(t, boundPath, "%s: the same path must enter and return from the actual callback", direction)
	}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		require.NotEqual(t, true, edge.Meta[basetypes.MetaQueryCandidateBranch], "query projections must not be persisted")
		require.NotEqual(t, true, edge.Meta[basetypes.MetaQueryCallbackContext], "callback contexts must not be persisted")
	}
}

// recordCallableParameterQuery retains actual requests, native identities and outcomes for acceptance archives.
func recordCallableParameterQuery(t *testing.T, name string, request graphquery.QueryRequest, result any) {
	t.Helper()
	data, err := json.Marshal(map[string]any{"test": t.Name(), "case": name, "request": request, "result": result})
	require.NoError(t, err)
	t.Logf("FULL_VALUE_CALLBACK=%s", data)
}
