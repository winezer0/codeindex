package indexer_test

import (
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

func TestFasthttpContent(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) { checkFasthttpBackend(t, backend) })
	}
}

func checkFasthttpBackend(t *testing.T, backend string) {
	store, reopen := callableParameterStore(t, backend)
	options := pipeline.FullValueFlowOptions()
	cfg := DefaultConfig()
	cfg.ParserOptions = options
	registry := tsmgr.NewRegistry()
	registry.RegisterAllWithOptions(options)
	idx, err := indexer.New(store, registry, cfg, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, idx.Close()) })
	indexed, err := idx.IndexCtx(t.Context(), otherFixturePath("full-value-flow/external-http/fasthttp"))
	require.NoError(t, err)
	require.Empty(t, indexed.FailedFiles, "%+v", indexed.Errors)
	nodes := graph_testutil.AllNodes(t, t.Context(), store)
	edges := graph_testutil.AllEdges(t, t.Context(), store)
	checkFasthttpQueries(t, store)
	require.NoError(t, idx.Close())
	store = reopen()
	require.ElementsMatch(t, nodes, graph_testutil.AllNodes(t, t.Context(), store))
	require.ElementsMatch(t, edges, graph_testutil.AllEdges(t, t.Context(), store))
	checkFasthttpQueries(t, store)
}

func checkFasthttpQueries(t *testing.T, store graph_store.Store) {
	nodes := graph_testutil.AllNodes(t, t.Context(), store)
	edges := graph_testutil.AllEdges(t, t.Context(), store)
	engine, err := traverse.NewEngine(t.Context(), store)
	require.NoError(t, err)
	for _, prefix := range []string{"fast", "timeout", "deadline", "post"} {
		body := languageBaselineEndpoint(t, nodes, prefix+"Body", false)
		status := languageBaselineEndpoint(t, nodes, prefix+"Status", false)
		failure := languageBaselineEndpoint(t, nodes, prefix+"Error", false)
		call := fasthttpSourceCall(t, edges, body.ID)
		checkFasthttpSource(t, engine, call, body)
		checkFasthttpSource(t, engine, call, status)
		checkFasthttpSource(t, engine, call, failure)
	}
}

func fasthttpSourceCall(t *testing.T, edges []*basetypes.Edge, result string) string {
	for _, edge := range edges {
		if edge.Kind == basetypes.EdgeReturnsTo && edge.To == result && edge.Meta[basetypes.MetaContentModel] == "go.fasthttp.body" {
			return edge.From
		}
	}
	t.Fatalf("missing exact fasthttp body model for %s", result)
	return ""
}

func checkFasthttpSource(t *testing.T, engine *traverse.Engine, call string, target *basetypes.Node) {
	for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
		request := graphquery.QueryRequest{Starts: []string{call}, Targets: []string{target.ID}, Direction: direction,
			Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true,
				Scope: querypolicy.GraphScope{ScopeID: target.ScopeID}, SourceReturnIndexes: map[string][]int{call: {1}}}}
		if direction == querypolicy.DirectionReverse {
			request.Starts, request.Targets = request.Targets, request.Starts
		}
		result, err := engine.QueryContext(t.Context(), request)
		require.NoError(t, err)
		require.False(t, result.Truncated)
		require.Equal(t, target.Name == "fastBody" || target.Name == "timeoutBody" || target.Name == "deadlineBody" || target.Name == "postBody", len(result.Paths) > 0, "%s/%s", target.Name, direction)
	}
}
