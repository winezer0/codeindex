package resolver

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// implementsFixture builds a graph where type A and type B each have a method M
// matching interface I (same repo), so InferImplements should infer A→I, B→I.
func implementsFixture() *graph_memory.Graph {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "iface.go::I", Kind: basetypes.KindInterface, Name: "I", Meta: map[string]any{"methods": []string{"M"}}})
	for _, ty := range []string{"A", "B"} {
		g.AddNode(&basetypes.Node{ID: "x.go::" + ty, Kind: basetypes.KindType, Name: ty})
		g.AddNode(&basetypes.Node{ID: "x.go::" + ty + ".M", Kind: basetypes.KindMethod, Name: "M"})
		g.AddEdge(&basetypes.Edge{From: "x.go::" + ty + ".M", To: "x.go::" + ty, Kind: basetypes.EdgeMemberOf})
	}
	return g
}

func implementsEdges(g *graph_memory.Graph) map[string]bool {
	out := map[string]bool{}
	for _, e := range g.AllEdges() {
		if e.Kind == basetypes.EdgeImplements {
			out[e.From+"->"+e.To] = true
		}
	}
	return out
}

// TestInferImplementsScoped_ParityFull asserts the scoped pass, given the
// changed interface in its scope, re-derives the SAME implements edges as the
// full pass — even for implementor types in unchanged files (the EvictFile
// in-edge-drop regression guard).
func TestInferImplementsScoped_ParityFull(t *testing.T) {
	full := implementsFixture()
	New(full).InferImplements()
	wantEdges := implementsEdges(full)
	if len(wantEdges) != 2 {
		t.Fatalf("setup: expected 2 implements edges from full pass, got %d", len(wantEdges))
	}

	// Scope = the interface changed (its in-edges were dropped); scoped must
	// re-check every type against it.
	scoped := implementsFixture()
	New(scoped).InferImplementsScoped(map[string]bool{}, map[string]bool{"iface.go::I": true})
	if got := implementsEdges(scoped); len(got) != len(wantEdges) {
		t.Fatalf("scoped (changed iface) = %v, want %v", got, wantEdges)
	}
}

func TestInferImplementsScoped_AffectedType(t *testing.T) {
	// Only type A is affected (changed); scoped must re-check A against all
	// interfaces and add A->I, but not touch B.
	g := implementsFixture()
	New(g).InferImplementsScoped(map[string]bool{"x.go::A": true}, map[string]bool{})
	got := implementsEdges(g)
	if !got["x.go::A->iface.go::I"] {
		t.Errorf("expected A->I from affected type A, got %v", got)
	}
	if got["x.go::B->iface.go::I"] {
		t.Errorf("B was not affected and has no survivor edge here, must not be inferred: %v", got)
	}
}

func TestInferImplementsScoped_EmptyScopeNoWork(t *testing.T) {
	g := implementsFixture()
	if n := New(g).InferImplementsScoped(map[string]bool{}, map[string]bool{}); n != 0 {
		t.Errorf("empty scope must do zero work, added %d", n)
	}
	if len(implementsEdges(g)) != 0 {
		t.Errorf("empty scope must add no edges")
	}
}

// TestInferOverridesScoped_Parity: child C overrides parent P's method; scoped
// with the parent in scope re-derives the override edge.
func TestInferOverridesScoped_Parity(t *testing.T) {
	build := func() *graph_memory.Graph {
		g := graph_memory.New()
		g.AddNode(&basetypes.Node{ID: "p.go::P", Kind: basetypes.KindType, Name: "P"})
		g.AddNode(&basetypes.Node{ID: "p.go::P.M", Kind: basetypes.KindMethod, Name: "M", FilePath: "p.go"})
		g.AddEdge(&basetypes.Edge{From: "p.go::P.M", To: "p.go::P", Kind: basetypes.EdgeMemberOf})
		g.AddNode(&basetypes.Node{ID: "c.go::C", Kind: basetypes.KindType, Name: "C"})
		g.AddNode(&basetypes.Node{ID: "c.go::C.M", Kind: basetypes.KindMethod, Name: "M", FilePath: "c.go"})
		g.AddEdge(&basetypes.Edge{From: "c.go::C.M", To: "c.go::C", Kind: basetypes.EdgeMemberOf})
		g.AddEdge(&basetypes.Edge{From: "c.go::C", To: "p.go::P", Kind: basetypes.EdgeExtends, Origin: basetypes.OriginASTResolved})
		return g
	}
	overrideEdges := func(g *graph_memory.Graph) int {
		n := 0
		for _, e := range g.AllEdges() {
			if e.Kind == basetypes.EdgeOverrides {
				n++
			}
		}
		return n
	}
	full := build()
	New(full).InferOverrides()
	if overrideEdges(full) != 1 {
		t.Fatalf("setup: expected 1 override edge from full pass, got %d", overrideEdges(full))
	}
	// Parent changed → scope includes P; scoped must re-derive C.M->P.M.
	scoped := build()
	New(scoped).InferOverridesScoped(map[string]bool{"p.go::P": true})
	if overrideEdges(scoped) != 1 {
		t.Errorf("scoped override (parent in scope) = %d, want 1", overrideEdges(scoped))
	}
}
