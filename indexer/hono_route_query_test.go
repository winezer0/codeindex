package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/compose"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
)

// TestHonoRegistrationQueriesOnBothBackends exercises real parsing, synthesis, storage and projection.
// This core registration/projection regression remains enabled in short mode.
func TestHonoRegistrationQueriesOnBothBackends(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store := routeRegistrationStore(t, backend)
			registry := tsmgr.NewRegistry()
			registry.RegisterAll()
			idx, err := indexer.New(store, registry, DefaultConfig(), nil)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, idx.Close()) })
			_, err = idx.IndexCtx(t.Context(), otherFixturePath("hono-binding"))
			require.NoError(t, err)
			assertHonoRouteQueries(t, store)
		})
	}
}

// assertHonoRouteQueries checks positive bindings and all negative cross-handler pairs.
func assertHonoRouteQueries(t *testing.T, store graph_store.Store) {
	t.Helper()
	routes, handlers := map[string][]string{}, map[string]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), store) {
		if node.Kind == basetypes.KindFunction {
			handlers[node.Name] = node.ID
		}
		meta, _ := node.Meta[basetypes.MetaContractMeta].(map[string]any)
		if node.Kind == basetypes.KindContract && meta[basetypes.MetaFramework] == basetypes.FrameworkHono {
			path, _ := meta[basetypes.MetaPath].(string)
			routes[path] = append(routes[path], node.ID)
		}
	}
	want := map[string]string{"/alias": "second", "/namespace": "third", "/before": "first"}
	require.Len(t, routes, len(want)+1)
	engine, err := compose.NewEngine(t.Context(), store)
	require.NoError(t, err)
	for path, handler := range want {
		require.Len(t, routes[path], 1)
		assertHonoRouteTargets(t, engine, routes[path][0], handlers, handler)
	}
	require.Len(t, routes["/same"], 2)
	for _, route := range routes["/same"] {
		reader := store.(graph_store.ContextStructuredQueryReader)
		node, err := reader.GetNodeContext(t.Context(), route)
		require.NoError(t, err)
		want := map[int]string{12: "first", 15: "third"}[node.StartLine]
		require.NotEmpty(t, want)
		assertHonoRouteTargets(t, engine, route, handlers, want)
	}
}

// assertHonoRouteTargets uses only the production route projection, without synthetic stored calls.
func assertHonoRouteTargets(t *testing.T, engine *graphquery.QueryEngine, route string, handlers map[string]string, want string) {
	t.Helper()
	for _, name := range []string{"first", "second", "third", "ignored"} {
		require.NotEmpty(t, handlers[name])
		result, err := engine.Traverse.QueryContext(t.Context(), graphquery.QueryRequest{
			Starts: []string{route}, Targets: []string{handlers[name]}, Direction: querypolicy.DirectionForward,
			Policy: querypolicy.Policy{AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeRouteToHandler}, IncludeRouteHandlers: true,
				Budget: querypolicy.Budget{MaxDepth: 2}},
		})
		require.NoError(t, err)
		if name == want {
			require.Len(t, result.Paths, 1)
			require.Equal(t, []string{route, handlers[name]}, result.Paths[0].Nodes)
		} else {
			require.Empty(t, result.Paths, "route reached unrelated %s", name)
		}
	}
}
