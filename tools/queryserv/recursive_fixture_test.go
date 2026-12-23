package queryserv_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
)

// recursiveFixture indexes the shared source through the production parser and resolver.
func recursiveFixture(tb testing.TB, sqlite bool) (graph_store.Store, map[string]string) {
	tb.Helper()
	root, err := testfixture.Path("others/recursive-flow")
	if err != nil {
		tb.Fatal(err)
	}
	var store graph_store.Store = graph_memory.New()
	var database string
	if sqlite {
		database = filepath.Join(tb.TempDir(), "recursive.sqlite")
		store, err = graph_sqlite.Open(database)
		if err != nil {
			tb.Fatal(err)
		}
	}
	registry := tsmgr.NewRegistry()
	registry.RegisterAll()
	config := indexer.DefaultConfig()
	config.MaxWorkers, config.CrashIsolation = 1, false
	config.EnableLSP, config.EnableSCIP, config.EnableSemanticPhase = false, false, false
	config.ParserOptions = pipeline.FullValueFlowOptions()
	idx, err := indexer.New(store, registry, config, nil)
	if err != nil {
		tb.Fatal(err)
	}
	if _, err := idx.IndexCtx(tb.Context(), root); err != nil {
		tb.Fatal(err)
	}
	if sqlite {
		if err := store.(*graph_sqlite.Store).Close(); err != nil {
			tb.Fatal(err)
		}
		reopened, err := graph_sqlite.Open(database)
		if err != nil {
			tb.Fatal(err)
		}
		store = reopened
		tb.Cleanup(func() {
			if err := reopened.Close(); err != nil {
				tb.Error(err)
			}
		})
	}
	nodes, err := store.AllNodesContext(tb.Context())
	if err != nil {
		tb.Fatal(err)
	}
	ids := map[string]string{}
	for _, node := range nodes {
		if node.Kind == basetypes.KindFunction && node.FilePath != "" {
			ids[node.Name] = node.ID
		}
	}
	for _, name := range []string{"DirectEntry", "Direct", "MutualEntry", "First", "Second", "PlainEntry", "Sink", "Unreachable"} {
		if ids[name] == "" {
			tb.Fatalf("missing source function %s", name)
		}
		edges, err := graph_store.ReadInEdgesStrict(tb.Context(), store, ids[name])
		if err != nil {
			tb.Fatal(err)
		}
		for _, edge := range edges {
			if edge.Kind != basetypes.EdgeParamOf {
				continue
			}
			for _, node := range nodes {
				if node.ID == edge.From && node.Name == "value" {
					ids[name+".value"] = node.ID
				}
			}
		}
		if ids[name+".value"] == "" {
			tb.Fatalf("missing value parameter of %s", name)
		}
	}
	return store, ids
}
