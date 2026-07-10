package resolver_test

// Guards the cache-routing fix: during ResolveAll the per-pass name
// cache (warmLookupCache) must serve the method/function/type/field
// cascade, so the worker pool issues ZERO per-edge FindNodesByNameInRepo
// store calls. Before the fix, warmLookupCache seeded names from the raw
// `UNRS::*.<name>` stub id (never stripped), so every cascade
// lookup missed the cache and fell through to a per-edge
// FindNodesByNameInRepo — the warmup storm/hang on the 100k+ multi-repo
// prefixed-stub population.

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/parser/basetypes"
)

// countingStore wraps the in-memory graph and counts the repo-scoped
// per-edge lookup the cascade used to fire once per pending edge.
type countingStore struct {
	*graph_memory.Graph
	findInRepoCalls int
}

func (c *countingStore) FindNodesByNameInRepo(name, repo string) []*basetypes.Node {
	c.findInRepoCalls++
	return c.Graph.FindNodesByNameInRepo(name, repo)
}

func TestResolveAll_Cascade_ServedFromCache_NoPerEdgeLookup(t *testing.T) {
	g := graph_memory.New()
	cs := &countingStore{Graph: g}

	// A method call (resolveMethodCall path) and a plain function call
	// (resolveFunctionCall path) — both went through FindNodesByNameInRepo.
	g.AddNode(&basetypes.Node{ID: "r1/a.go::Caller", Name: "Caller", Kind: basetypes.KindFunction, FilePath: "r1/a.go", PkgName: "r1"})
	g.AddNode(&basetypes.Node{ID: "r1/b.go::doThing", Name: "doThing", Kind: basetypes.KindMethod, FilePath: "r1/b.go", PkgName: "r1", Meta: map[string]any{basetypes.MetaReceiver: "T"}})
	g.AddNode(&basetypes.Node{ID: "r1/c.go::helper", Name: "helper", Kind: basetypes.KindFunction, FilePath: "r1/c.go", PkgName: "r1"})
	g.AddEdge(&basetypes.Edge{From: "r1/a.go::Caller", To: "UNRS::*.doThing", Kind: basetypes.EdgeCalls, SourceFile: "r1/a.go", Line: 1})
	g.AddEdge(&basetypes.Edge{From: "r1/a.go::Caller", To: "UNRS::helper", Kind: basetypes.EdgeCalls, SourceFile: "r1/a.go", Line: 2})

	// graph_memory.Graph is not a BackendResolver, so ResolveAll runs the pure
	// Go worker-pool path — exactly the cascade under test.
	resolver.New(cs).ResolveAll()

	if cs.findInRepoCalls != 0 {
		t.Errorf("cascade issued %d per-edge FindNodesByNameInRepo calls; want 0 (cache should serve them)", cs.findInRepoCalls)
	}
}
