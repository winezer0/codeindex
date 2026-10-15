package indexer_test

import (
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

// TestGenericConstructorBackendParity protects core persisted declaration and construction facts.
func TestGenericConstructorBackendParity(t *testing.T) {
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
			if _, err := idx.IndexCtx(t.Context(), otherFixturePath("generic-constructor-contracts")); err != nil {
				t.Fatal(err)
			}
			facts[backend] = genericConstructorFacts(t, store)
		})
	}
	if !slices.Equal(facts["memory"], facts["sqlite"]) {
		t.Fatalf("memory=%v sqlite=%v", facts["memory"], facts["sqlite"])
	}
}

// genericConstructorFacts checks resolved targets and returns canonical parity signatures.
func genericConstructorFacts(t *testing.T, store graph_store.Store) []string {
	t.Helper()
	nodes := map[string]*basetypes.Node{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), store) {
		nodes[node.ID] = node
	}
	var facts []string
	boundOwners := map[string]string{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		if node := nodes[edge.From]; node != nil && node.Kind == basetypes.KindGenericParam && edge.Kind == basetypes.EdgeMemberOf {
			if owner := nodes[edge.To]; owner != nil {
				boundOwners[node.ID] = owner.Name
			}
		}
	}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		from, to := nodes[edge.From], nodes[edge.To]
		if from == nil || to == nil {
			continue
		}
		if from.Kind == basetypes.KindGenericParam && edge.Kind == basetypes.EdgeTypedAs {
			if to.Name != "IBase" || from.Name != "T" || from.StartCol <= 0 {
				t.Fatalf("invalid bound: %+v", edge)
			}
			owner := boundOwners[from.ID]
			want := "IBase"
			if owner == "Box" {
				want = "IBase, new()"
			}
			if from.Meta[basetypes.MetaBound] != want {
				t.Fatalf("bound=%v want=%s", from.Meta, want)
			}
			facts = append(facts, fmt.Sprintf("bound:%s:%s:%s", owner, from.Name, to.Name))
		}
		if edge.Kind == basetypes.EdgeInstantiates {
			wantCol := 40
			if from.Name == "alias" {
				wantCol = 37
			}
			if from.Name != "create" && from.Name != "alias" || to.Name != "Widget" || edge.Line != 3 || edge.SourceCol != wantCol {
				t.Fatalf("invalid instantiates: %+v", edge)
			}
			facts = append(facts, "construct:"+from.Name+":Widget")
		}
	}
	slices.Sort(facts)
	want := []string{"bound:Box:T:IBase", "bound:Other:T:IBase", "construct:alias:Widget", "construct:create:Widget"}
	if !slices.Equal(facts, want) {
		t.Fatalf("facts=%v want=%v", facts, want)
	}
	return facts
}
