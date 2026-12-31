package indexer_test

import (
	"context"
	"fmt"
	"slices"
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

// TestJavaReturnChainBackendParity keeps resolved and pending facts across stores.
func TestJavaReturnChainBackendParity(t *testing.T) {
	facts := map[string][]string{}
	pending := map[string][]string{}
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
			cfg.ParserOptions = pipeline.FullValueFlowOptions()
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
			result, err := idx.IndexCtx(t.Context(), otherFixturePath("java-chain"))
			if err != nil {
				t.Fatal(err)
			}
			if len(result.FailedFiles) != 0 {
				t.Fatalf("index failed for files %v: %+v", result.FailedFiles, result.Errors)
			}
			if idx.SemanticMgr() == nil {
				t.Fatal("semantic phase was not enabled")
			}
			for _, edge := range graph_testutil.AllEdges(t, context.Background(), store) {
				if edge == nil || edge.SourceFile != "ExternalUse.java" || edge.Line != 6 {
					continue
				}
				if edge.Kind == basetypes.EdgeCalls || edge.Kind == basetypes.EdgeReads || edge.Kind == basetypes.EdgeArgOf {
					facts[backend] = append(facts[backend], fmt.Sprintf("%s:%s:%s", edge.Kind, edge.From, edge.To))
				}
			}
			for _, fact := range result.UnresolvedDataflowEvidence {
				if fact.SourceFile == "UnknownUse.java" && fact.Kind == basetypes.EdgeArgOf {
					pending[backend] = append(pending[backend], fmt.Sprintf("%s:%d:%s:%s", fact.Kind, fact.Line, fact.SourceKey, fact.Reason))
				}
			}
			slices.Sort(facts[backend])
			slices.Sort(pending[backend])
			if len(facts[backend]) < 6 || len(pending[backend]) != 1 {
				t.Errorf("chain facts=%v pending=%v", facts[backend], pending[backend])
			}
		})
	}
	if !slices.Equal(facts["memory"], facts["sqlite"]) || !slices.Equal(pending["memory"], pending["sqlite"]) {
		t.Errorf("memory facts=%v pending=%v; sqlite facts=%v pending=%v", facts["memory"], pending["memory"], facts["sqlite"], pending["sqlite"])
	}
}
