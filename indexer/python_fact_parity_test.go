package indexer_test

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
)

// TestPythonFactBackendParity checks corrected config and PubSub facts through semantic indexing.
func TestPythonFactBackendParity(t *testing.T) {
	facts := map[string][]string{}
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
			cfg := indexer.DefaultConfig()
			cfg.EnableLSP, cfg.EnableSCIP, cfg.EnableTSTypes = false, false, false
			cfg.CrashIsolation = false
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
			if _, err := idx.IndexCtx(t.Context(), otherFixturePath("receiver-flow/python")); err != nil {
				t.Fatal(err)
			}
			if idx.SemanticMgr() == nil {
				t.Fatal("semantic phase disabled")
			}
			for _, edge := range graph_testutil.AllEdges(t, context.Background(), store) {
				if edge == nil || edge.SourceFile != "Flow.py" {
					continue
				}
				if edge.Kind == basetypes.EdgeReadsConfig && edge.Line == 124 || edge.Kind == basetypes.EdgeEmits && edge.Line == 132 {
					facts[backend] = append(facts[backend], fmt.Sprintf("%d:%s:%s:%s", edge.Line, edge.Kind, edge.From, edge.To))
				}
			}
			sort.Strings(facts[backend])
			if len(facts[backend]) != 2 {
				t.Errorf("selected facts=%v, want 2", facts[backend])
			}
		})
	}
	if !slices.Equal(facts["memory"], facts["sqlite"]) {
		t.Errorf("memory=%v sqlite=%v", facts["memory"], facts["sqlite"])
	}
}
