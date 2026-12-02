package indexer_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/resolver/contracts"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
)

// TestIndexPHPLaravelRouteAlias checks persisted facade and handler facts.
func TestIndexPHPLaravelRouteAlias(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store, reopen := callableParameterStore(t, backend)
			cfg := DefaultConfig()
			registry := tsmgr.NewRegistry()
			registry.RegisterAllWithOptions(cfg.ParserOptions)
			idx, err := indexer.New(store, registry, cfg, nil)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, idx.Close()) })
			indexed, err := idx.IndexCtx(t.Context(), otherFixturePath("php-laravel-route-alias"))
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles, "%+v", indexed.Errors)
			require.Zero(t, indexed.SkippedFiles)
			require.Equal(t, 3, indexed.FileCount)
			t.Run("initial", func(t *testing.T) { checkPHPLaravelRouteAlias(t, store) })
			require.NoError(t, idx.Close())
			store = reopen()
			t.Run("reopen", func(t *testing.T) { checkPHPLaravelRouteAlias(t, store) })
		})
	}
}

// checkPHPLaravelRouteAlias excludes same-name controllers from route provider resolution.
func checkPHPLaravelRouteAlias(t *testing.T, graph graph_store.Store) {
	t.Helper()
	var routes int
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || node.Kind != basetypes.KindEvent || node.Meta[basetypes.MetaFramework] != basetypes.FrameworkLaravel {
			continue
		}
		if node.Meta[basetypes.MetaContractID] != "http::GET::/users" {
			t.Fatalf("unexpected Laravel route: %#v", node.Meta)
		}
		handlers, err := json.Marshal(node.Meta[basetypes.MetaRouteHandlers])
		require.NoError(t, err)
		require.Equal(t, `["App\\Http\\Controllers\\UserController.index"]`, string(handlers))
		routes++
	}
	if routes != 1 {
		t.Fatalf("Laravel routes=%d", routes)
	}
	if _, err := contracts.Resolve(graph, contracts.Options{Context: t.Context()}); err != nil {
		t.Fatal(err)
	}
	var routeID, contractID, correctID string
	wrongIDs := map[string]bool{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil {
			continue
		}
		if node.Kind == basetypes.KindEvent && node.Meta[basetypes.MetaContractID] == "http::GET::/users" {
			routeID = node.ID
		}
		if node.Kind == basetypes.KindContract && node.Meta[basetypes.MetaContractID] == "http::GET::/users" {
			contractID = node.ID
		}
		if node.Kind == basetypes.KindMethod && node.Name == "index" {
			if node.PkgName == `App\Http\Controllers` && node.TypeName == `app\http\controllers\usercontroller` {
				correctID = node.ID
			} else {
				wrongIDs[node.ID] = true
			}
		}
	}
	if routeID == "" || contractID == "" || correctID == "" || len(wrongIDs) != 2 {
		t.Fatalf("route=%q contract=%q correct=%q wrong=%#v", routeID, contractID, correctID, wrongIDs)
	}
	var correct int
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeProvides || (edge.To != routeID && edge.To != contractID) {
			continue
		}
		if wrongIDs[edge.From] {
			t.Fatalf("unrelated controller provides route: %#v", edge)
		}
		if edge.From == correctID && edge.To == contractID {
			correct++
		}
	}
	if correct != 1 {
		t.Fatalf("UserController provides=%d", correct)
	}
}
