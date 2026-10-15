package indexer_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery"
	querycompose "github.com/winezer0/codeindex/graph/graphquery/compose"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
)

// TestKotlinFieldAndCompanionBackendParity checks Phase 1–3 and semantic storage.
func TestKotlinFieldAndCompanionBackendParity(t *testing.T) {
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
			cfg := DefaultConfig()
			cfg.EnableSemanticPhase = true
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
			if _, err := idx.IndexCtx(t.Context(), otherFixturePath("kotlin-contracts")); err != nil {
				t.Fatal(err)
			}
			if idx.SemanticMgr() == nil {
				t.Fatal("semantic phase disabled")
			}
			ids := map[string]string{}
			for _, node := range graph_testutil.AllNodes(t, t.Context(), store) {
				if node == nil {
					continue
				}
				switch {
				case node.Kind == basetypes.KindType && (node.Name == "FirstOwner" || node.Name == "SecondOwner"):
					ids[node.Name] = node.ID
				case node.Kind == basetypes.KindType && node.Name == "Companion":
					owner, _ := node.Meta[basetypes.MetaReceiver].(string)
					ids[owner+".Companion"] = node.ID
				case node.Kind == basetypes.KindField && node.Name == "x" && node.Meta[basetypes.MetaReceiver] == "FlowBox":
					ids["field"] = node.ID
				case node.Kind == basetypes.KindMethod && node.Name == "move":
					ids["move"] = node.ID
				case node.Kind == basetypes.KindParam && node.Name == "v":
					ids["param"] = node.ID
				case node.Kind == basetypes.KindLocal && node.Name == "saved":
					ids["local"] = node.ID
				}
			}
			for _, key := range []string{"FirstOwner", "SecondOwner", "FirstOwner.Companion", "SecondOwner.Companion", "field", "move", "param", "local"} {
				if ids[key] == "" {
					t.Fatalf("missing %s node", key)
				}
			}
			wanted := map[string]bool{
				fmt.Sprintf("%s:%s:%s", basetypes.EdgeContains, ids["FirstOwner"], ids["FirstOwner.Companion"]):   false,
				fmt.Sprintf("%s:%s:%s", basetypes.EdgeContains, ids["SecondOwner"], ids["SecondOwner.Companion"]): false,
				fmt.Sprintf("%s:%s:%s", basetypes.EdgeWrites, ids["move"], ids["field"]):                          false,
				fmt.Sprintf("%s:%s:%s", basetypes.EdgeReads, ids["move"], ids["field"]):                           false,
				fmt.Sprintf("%s:%s:%s", basetypes.EdgeValueFlow, ids["param"], ids["field"]):                      false,
				fmt.Sprintf("%s:%s:%s", basetypes.EdgeValueFlow, ids["field"], ids["local"]):                      false,
			}
			for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
				if edge == nil {
					continue
				}
				key := fmt.Sprintf("%s:%s:%s", edge.Kind, edge.From, edge.To)
				if _, ok := wanted[key]; ok {
					wanted[key] = true
				}
			}
			for key, present := range wanted {
				if !present {
					t.Errorf("missing persisted fact %s", key)
				} else {
					facts[backend] = append(facts[backend], key)
				}
			}
			engine, err := querycompose.NewEngine(t.Context(), store)
			if err != nil {
				t.Fatal(err)
			}
			paths, err := engine.Traverse.QueryContext(t.Context(), graphquery.QueryRequest{
				Starts: []string{ids["param"]}, Targets: []string{ids["local"]}, Direction: querypolicy.DirectionForward,
				Policy: querypolicy.Policy{Projection: querypolicy.ProjectionPersistedOnly, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeValueFlow}, Budget: querypolicy.Budget{MaxDepth: 3, MaxPaths: 10, MaxStates: 1000}, ReturnMode: querypolicy.ReturnShortestPair},
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(paths.Paths) == 0 || paths.Truncated {
				t.Fatalf("param-to-local query paths=%#v truncated=%t", paths.Paths, paths.Truncated)
			}
			slices.Sort(facts[backend])
		})
	}
	if !slices.Equal(facts["memory"], facts["sqlite"]) {
		t.Fatalf("memory=%v sqlite=%v", facts["memory"], facts["sqlite"])
	}
}
