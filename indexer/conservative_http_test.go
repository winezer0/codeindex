package indexer_test

import (
	"encoding/json"
	"testing"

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

// TestConservativeHTTPContent checks native parsing, materialization, persistence and directional queries.
// It remains enabled in short mode because invocation isolation and candidate preservation are core correctness gates.
func TestConservativeHTTPContent(t *testing.T) {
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
			indexed, err := idx.IndexCtx(t.Context(), otherFixturePath("full-value-flow/external-http/go"))
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles, "%+v", indexed.Errors)
			nodes := graph_testutil.AllNodes(t, t.Context(), store)
			edges := graph_testutil.AllEdges(t, t.Context(), store)
			before := assertConservativeHTTPQueries(t, store)
			require.NoError(t, idx.Close())
			store = reopen()
			require.ElementsMatch(t, nodes, graph_testutil.AllNodes(t, t.Context(), store))
			require.ElementsMatch(t, edges, graph_testutil.AllEdges(t, t.Context(), store))
			require.Equal(t, before, assertConservativeHTTPQueries(t, store))
		})
	}
}

// conservativeHTTPPositive identifies the actual source-to-content positive cases in the shared native fixture.
func conservativeHTTPPositive(name string) bool {
	switch name {
	case "unknown", "output", "alias", "callback", "cbReturn", "async", "receiver", "copy", "error", "read", "full", "least", "scanner", "token", "decode", "branch", "return", "repeat", "retained", "decoded", "cross", "partial":
		return true
	default:
		return false
	}
}

// assertModeledHTTPSource checks HTTP callable return provenance without equating its request argument with content.
func assertModeledHTTPSource(t *testing.T, engine *traverse.Engine, nodes []*basetypes.Node, edges []*basetypes.Edge) {
	for _, test := range []httpSourceCase{{"HTTPContent", "Get", "httpOut"}, {"HTTPPostContent", "Post", "postOut"}, {"HTTPClientContent", "Get", "clientOut"}, {"HTTPDoContent", "Do", "doOut"}} {
		assertHTTPSourceCase(t, engine, nodes, edges, test)
	}
}

type httpSourceCase struct{ owner, callee, output string }

// assertHTTPSourceCase checks an actual modeled response producer in both query directions.
func assertHTTPSourceCase(t *testing.T, engine *traverse.Engine, nodes []*basetypes.Node, edges []*basetypes.Edge, test httpSourceCase) {
	t.Helper()
	owner := ""
	for _, node := range nodes {
		if node.Name == test.owner && node.Kind == basetypes.KindFunction {
			owner = node.ID
		}
	}
	require.NotEmpty(t, owner)
	source := ""
	for _, edge := range edges {
		if edge.Kind == basetypes.EdgeCalls && edge.From == owner && basetypes.ToNodeFromID(edge.To).Name == test.callee {
			source = edge.To
		}
	}
	require.NotEmpty(t, source)
	target := languageBaselineEndpoint(t, nodes, test.output, false)
	for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
		request := graphquery.QueryRequest{Starts: []string{source}, Targets: []string{target.ID}, Direction: direction,
			Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true,
				Scope: querypolicy.GraphScope{ScopeID: target.ScopeID}, SourceReturnIndexes: map[string][]int{source: {0}}}}
		if direction == querypolicy.DirectionReverse {
			request.Starts, request.Targets = request.Targets, request.Starts
		}
		result, err := engine.QueryContext(t.Context(), request)
		require.NoError(t, err)
		encoded, err := json.Marshal(result)
		require.NoError(t, err)
		t.Logf("MODELED_HTTP direction=%s result=%s", direction, encoded)
		require.NotEmpty(t, result.Paths)
		require.False(t, result.Truncated)
		for _, gap := range result.Gaps {
			if gap.Code == basetypes.GapValueDefinitionMissing && gap.Diagnostic == nil {
				require.NotEmpty(t, gap.BreakpointNodeID)
			}
		}
		for _, path := range result.Paths {
			modeled := false
			for _, edge := range path.Edges {
				modeled = modeled || edge.Meta[basetypes.MetaContentModel] != nil
			}
			require.True(t, modeled)
		}
	}
}

// assertConservativeHTTPQueries compares actual paths and gaps across graph lifecycle boundaries.
func assertConservativeHTTPQueries(t *testing.T, store graph_store.Store) map[string]any {
	t.Helper()
	nodes := graph_testutil.AllNodes(t, t.Context(), store)
	recorded := map[string]any{}
	engine, err := traverse.NewEngine(t.Context(), store)
	require.NoError(t, err)
	for _, name := range []string{"http", "isolated", "unknown", "output", "before", "distinct", "alias", "replaced", "callback", "cbReturn", "cbIsolated", "async", "receiver", "copy", "error", "post", "client", "do", "read", "full", "least", "scanner", "token", "decode", "overwrite", "branch", "count", "clean", "return", "repeat", "ordered", "retained", "decoded", "cross", "partial"} {
		source := languageBaselineEndpoint(t, nodes, name+"Input", true)
		target := languageBaselineEndpoint(t, nodes, name+"Out", false)
		for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
			request := graphquery.QueryRequest{Starts: []string{source.ID}, Targets: []string{target.ID}, Direction: direction,
				Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true,
					Scope:  querypolicy.GraphScope{ScopeID: source.ScopeID},
					Budget: querypolicy.Budget{MaxNodes: 256, MaxEdges: 512, MaxDepth: 16, MaxPaths: 32, MaxStates: 1024, MaxFanout: 32, MaxCandidates: 64}}}
			if direction == querypolicy.DirectionReverse {
				request.Starts, request.Targets = request.Targets, request.Starts
			}
			result, err := engine.QueryContext(t.Context(), request)
			require.NoError(t, err)
			recorded[name+":"+string(direction)] = []any{result.Paths, result.BoundaryPaths, result.Gaps, result.Truncated}
			encoded, err := json.Marshal(result)
			require.NoError(t, err)
			t.Logf("CONSERVATIVE_HTTP case=%s direction=%s result=%s", name, direction, encoded)
			if !conservativeHTTPPositive(name) {
				require.Empty(t, result.Paths)
				continue
			}
			require.NotEmpty(t, result.Paths)
			require.NotEmpty(t, result.Gaps)
			require.False(t, result.Truncated)
			for _, path := range result.Paths {
				require.Equal(t, basetypes.ValueProofCandidate, path.ValueProof)
			}
			unknown := false
			for _, gap := range result.Gaps {
				if gap.Code == basetypes.GapOpaqueValueFlow {
					unknown = true
					if gap.Diagnostic == nil {
						require.NotEmpty(t, gap.BreakpointNodeID, "compact persisted gaps retain their graph anchor")
						continue
					}
					require.Positive(t, gap.Diagnostic.Line)
					require.Positive(t, gap.Diagnostic.Column)
				}
			}
			require.True(t, unknown, "opaque calls must remain visible as detailed or compact gaps")
			request.Policy.IncludePotentialCandidates = false
			verified, err := engine.QueryContext(t.Context(), request)
			require.NoError(t, err)
			for _, path := range verified.Paths {
				require.NotEqual(t, basetypes.ValueProofVerified, path.ValueProof, "opaque dependencies cannot become verified")
			}
		}
	}
	assertModeledHTTPSource(t, engine, nodes, graph_testutil.AllEdges(t, t.Context(), store))
	assertNativeContentModels(t, nodes, graph_testutil.AllEdges(t, t.Context(), store))
	return recorded
}
