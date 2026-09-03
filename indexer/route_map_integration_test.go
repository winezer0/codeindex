package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

func TestIndexCtx_ForceRouteMapAddsProjectLevelRouteFacts(t *testing.T) {
	cfg := DefaultConfig()
	cfg.RouteMapMode = "force"
	fixture := NewRepoFixture().SetGoMod("example.com/routemap").AddGoFiles(map[string]string{
		"routes.go": `package app

import "net/http"

const apiPrefix = "/api"

func handler(http.ResponseWriter, *http.Request) {}

func register(mux *http.ServeMux) {
	mux.HandleFunc("GET "+apiPrefix+"/users", handler)
}

func setup() {
	mux := http.NewServeMux()
	register(mux)
}`,
	})
	graph, _, _ := IndexFixture(t, fixture, cfg)
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || node.Kind != basetypes.KindEvent || node.Meta == nil {
			continue
		}
		if node.Meta[basetypes.MetaEventKind] == basetypes.EventKindRoute && node.Meta[basetypes.MetaRouterFrameworkProof] == "routemap" {
			return
		}
	}
	t.Fatal("force routemap did not add a route fact")
}
