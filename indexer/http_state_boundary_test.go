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

// TestHTTPStateBoundaries remains enabled in short mode as a low-miss correctness gate.
func TestHTTPStateBoundaries(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) { checkHTTPStateBackend(t, backend) })
	}
}

func checkHTTPStateBackend(t *testing.T, backend string) {
	store, reopen := callableParameterStore(t, backend)
	options := pipeline.FullValueFlowOptions()
	cfg := DefaultConfig()
	cfg.ParserOptions = options
	registry := tsmgr.NewRegistry()
	registry.RegisterAllWithOptions(options)
	idx, err := indexer.New(store, registry, cfg, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, idx.Close()) })
	indexed, err := idx.IndexCtx(t.Context(), otherFixturePath("full-value-flow/external-http/go-state"))
	require.NoError(t, err)
	require.Empty(t, indexed.FailedFiles, "%+v", indexed.Errors)
	nodes := graph_testutil.AllNodes(t, t.Context(), store)
	edges := graph_testutil.AllEdges(t, t.Context(), store)
	checkHTTPStateRestyReceiverIdentity(t, httpNodesByID(nodes), edges)
	checkHTTPStateQueries(t, store)
	require.NoError(t, idx.Close())
	store = reopen()
	require.ElementsMatch(t, nodes, graph_testutil.AllNodes(t, t.Context(), store))
	require.ElementsMatch(t, edges, graph_testutil.AllEdges(t, t.Context(), store))
	checkHTTPStateQueries(t, store)
}

// checkHTTPStateRestyReceiverIdentity keeps opaque state writes from replacing the typed Client receiver.
func checkHTTPStateRestyReceiverIdentity(t *testing.T, nodes map[string]*basetypes.Node, edges []*basetypes.Edge) {
	t.Helper()
	seen := map[string]bool{}
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || edge.SourceFile != "state.go" {
			continue
		}
		target := httpEdgeTargetIdentity(nodes, edge)
		if target.SymbolName() != "R" {
			continue
		}
		receiverType, _ := edge.Meta[basetypes.MetaReceiverType].(string)
		require.True(t, receiverType == "Client" || receiverType == "github.com/go-resty/resty/v2.Client", "R receiver at line %d = %q", edge.Line, receiverType)
		require.Equal(t, "github.com/go-resty/resty/v2", edge.Meta[basetypes.MetaImportPath], "R import at line %d", edge.Line)
		require.True(t, target.IsResolved, "R target at line %d: %+v", edge.Line, target)
		require.Equal(t, "Client", target.TypeName, "R target receiver at line %d", edge.Line)
		seen[edge.From] = true
	}
	require.Len(t, seen, 8, "each go-state function should retain its exact Resty Client.R target")
}

func checkHTTPStateQueries(t *testing.T, store graph_store.Store) {
	nodes := graph_testutil.AllNodes(t, t.Context(), store)
	engine, err := traverse.NewEngine(t.Context(), store)
	require.NoError(t, err)
	for _, name := range []string{"loop", "capture", "nested", "unknownCallback", "asyncConfig", "uninvoked", "laterCapture", "isolated"} {
		source := languageBaselineEndpoint(t, nodes, name+"Input", true)
		target := languageBaselineEndpoint(t, nodes, name+"Out", false)
		checkHTTPStatePair(t, engine, source, target)
	}
}

func checkHTTPStatePair(t *testing.T, engine *traverse.Engine, source, target *basetypes.Node) {
	t.Helper()
	want := source.Name != "uninvokedInput" && source.Name != "laterCaptureInput" && source.Name != "isolatedInput"
	for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
		request := graphquery.QueryRequest{Starts: []string{source.ID}, Targets: []string{target.ID}, Direction: direction,
			Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true, Scope: querypolicy.GraphScope{ScopeID: source.ScopeID}}}
		if direction == querypolicy.DirectionReverse {
			request.Starts, request.Targets = request.Targets, request.Starts
		}
		result, err := engine.QueryContext(t.Context(), request)
		require.NoError(t, err)
		assert.Equal(t, want, len(result.Paths) > 0, "%s/%s", source.Name, direction)
		assert.False(t, result.Truncated)
		for _, path := range result.Paths {
			require.Equal(t, basetypes.ValueProofCandidate, path.ValueProof)
		}
		if want {
			checkHTTPStateGaps(t, result.Gaps)
		}
	}
}

func checkHTTPStateGaps(t *testing.T, gaps []graphquery.QueryGap) {
	t.Helper()
	found := false
	for _, gap := range gaps {
		if gap.Code != basetypes.GapOpaqueValueFlow {
			continue
		}
		found = true
		if gap.Diagnostic == nil {
			require.NotEmpty(t, gap.BreakpointNodeID, "compacted uncertainty retains its graph anchor")
			continue
		}
		require.NotEmpty(t, gap.Diagnostic.Symbol)
		require.Positive(t, gap.Diagnostic.Line)
		require.Positive(t, gap.Diagnostic.Column)
	}
	require.True(t, found, "query-time structural uncertainty must retain its call-site explanation")
}
