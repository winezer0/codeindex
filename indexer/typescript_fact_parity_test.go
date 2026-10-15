package indexer_test

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
)

// TestTypeScriptPubSubFactsMatchAcrossBackends checks persisted event identities.
func TestTypeScriptPubSubFactsMatchAcrossBackends(t *testing.T) {
	actual := map[string][]string{}
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var store graph_store.Store = graph_memory.New()
			if backend == "sqlite" {
				disk, err := graph_sqlite.Open(":memory:")
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := disk.Close(); err != nil {
						t.Error(err)
					}
				})
				store = disk
			}
			cfg := DefaultConfig()
			cfg.ParserOptions = pipeline.FullValueFlowOptions()
			registry := tsmgr.NewRegistry()
			registry.RegisterAll()
			idx, err := indexer.New(store, registry, cfg, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := idx.Close(); err != nil {
					t.Error(err)
				}
			})
			if _, err := idx.IndexCtx(t.Context(), otherFixturePath("typescript-render-flow")); err != nil {
				t.Fatal(err)
			}
			for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
				if edge == nil || !strings.HasSuffix(edge.SourceFile, "PubSub.ts") ||
					(edge.Kind != basetypes.EdgeEmits && edge.Kind != basetypes.EdgeListensOn) {
					continue
				}
				actual[backend] = append(actual[backend], fmt.Sprintf("%d:%s:%s:%s:%v", edge.Line, edge.Kind, edge.From, edge.To, edge.Meta[basetypes.MetaTransport]))
			}
			sort.Strings(actual[backend])
			if len(actual[backend]) != 4 {
				t.Errorf("persisted PubSub facts=%v, want four", actual[backend])
			}
		})
	}
	if !slices.Equal(actual["memory"], actual["sqlite"]) {
		t.Errorf("memory=%v sqlite=%v", actual["memory"], actual["sqlite"])
	}
}

// TestTypeScriptObjectRouteFactsMatchAcrossBackends checks route contract parity.
func TestTypeScriptObjectRouteFactsMatchAcrossBackends(t *testing.T) {
	actual := map[string][]string{}
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var store graph_store.Store = graph_memory.New()
			if backend == "sqlite" {
				disk, err := graph_sqlite.Open(":memory:")
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := disk.Close(); err != nil {
						t.Error(err)
					}
				})
				store = disk
			}
			registry := tsmgr.NewRegistry()
			registry.RegisterAll()
			idx, err := indexer.New(store, registry, DefaultConfig(), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := idx.Close(); err != nil {
					t.Error(err)
				}
			})
			if _, err := idx.IndexCtx(t.Context(), otherFixturePath("typescript-render-flow")); err != nil {
				t.Fatal(err)
			}
			for _, node := range graph_testutil.AllNodes(t, t.Context(), store) {
				if node == nil || node.Meta[basetypes.MetaEventKind] != basetypes.EventKindRoute ||
					(!strings.HasSuffix(node.FilePath, "FastifyObject.ts") && !strings.HasSuffix(node.FilePath, "HapiObject.ts")) {
					continue
				}
				actual[backend] = append(actual[backend], fmt.Sprintf("%s:%s:%s:%s", node.FilePath, node.Meta[basetypes.MetaFramework], node.Meta[basetypes.MetaHTTPMethod], node.Meta[basetypes.MetaContractID]))
			}
			sort.Strings(actual[backend])
			if len(actual[backend]) != 4 {
				t.Errorf("persisted object routes=%v, want four", actual[backend])
			}
		})
	}
	if !slices.Equal(actual["memory"], actual["sqlite"]) {
		t.Errorf("memory=%v sqlite=%v", actual["memory"], actual["sqlite"])
	}
}
