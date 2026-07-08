package resolver

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestInferOverrides_MatchesByMethodName builds a small graph with
// child & parent classes, then asserts that InferOverrides materialises
// EdgeOverrides for each child method whose name matches a parent
// method.
func TestInferOverrides_MatchesByMethodName(t *testing.T) {
	g := graph_memory.New()

	parent := &basetypes.Node{ID: "p.ts::Animal", Kind: basetypes.KindType, Name: "Animal", Language: "typescript"}
	child := &basetypes.Node{ID: "p.ts::Dog", Kind: basetypes.KindType, Name: "Dog", Language: "typescript"}
	parentSpeak := &basetypes.Node{ID: "p.ts::Animal.speak", Kind: basetypes.KindMethod, Name: "speak", Language: "typescript", FilePath: "p.ts", StartLine: 5}
	parentEat := &basetypes.Node{ID: "p.ts::Animal.eat", Kind: basetypes.KindMethod, Name: "eat", Language: "typescript", FilePath: "p.ts", StartLine: 8}
	childSpeak := &basetypes.Node{ID: "p.ts::Dog.speak", Kind: basetypes.KindMethod, Name: "speak", Language: "typescript", FilePath: "p.ts", StartLine: 15}
	childRun := &basetypes.Node{ID: "p.ts::Dog.run", Kind: basetypes.KindMethod, Name: "run", Language: "typescript", FilePath: "p.ts", StartLine: 18}

	for _, n := range []*basetypes.Node{parent, child, parentSpeak, parentEat, childSpeak, childRun} {
		g.AddNode(n)
	}
	// Membership.
	g.AddEdge(&basetypes.Edge{From: parentSpeak.ID, To: parent.ID, Kind: basetypes.EdgeMemberOf, SourceFile: "p.ts", Line: 5})
	g.AddEdge(&basetypes.Edge{From: parentEat.ID, To: parent.ID, Kind: basetypes.EdgeMemberOf, SourceFile: "p.ts", Line: 8})
	g.AddEdge(&basetypes.Edge{From: childSpeak.ID, To: child.ID, Kind: basetypes.EdgeMemberOf, SourceFile: "p.ts", Line: 15})
	g.AddEdge(&basetypes.Edge{From: childRun.ID, To: child.ID, Kind: basetypes.EdgeMemberOf, SourceFile: "p.ts", Line: 18})
	// Hierarchy edge.
	g.AddEdge(&basetypes.Edge{From: child.ID, To: parent.ID, Kind: basetypes.EdgeExtends, SourceFile: "p.ts", Line: 10, Origin: basetypes.OriginASTResolved})

	r := New(g)
	added := r.InferOverrides()
	if added != 1 {
		t.Fatalf("expected 1 override, got %d", added)
	}

	// Walk overrides edges from the child speak method and check it
	// targets the parent speak method.
	out := g.GetOutEdges(childSpeak.ID)
	var found bool
	for _, e := range out {
		if e.Kind == basetypes.EdgeOverrides && e.To == parentSpeak.ID {
			found = true
			if e.Origin != basetypes.OriginASTResolved {
				t.Errorf("expected origin ast_resolved, got %q", e.Origin)
			}
		}
	}
	if !found {
		t.Fatal("expected EdgeOverrides Dog.speak → Animal.speak")
	}

	// The only-in-child method should have no override.
	for _, e := range g.GetOutEdges(childRun.ID) {
		if e.Kind == basetypes.EdgeOverrides {
			t.Fatalf("Dog.run should not override anything; got %v", e)
		}
	}
}

// TestInferOverrides_RespectsMinTier promotes inferred edges to the
// appropriate origin based on the parent edge.
func TestInferOverrides_RespectsMinTier(t *testing.T) {
	g := graph_memory.New()
	parent := &basetypes.Node{ID: "i.ts::I", Kind: basetypes.KindInterface, Name: "I", Language: "typescript"}
	child := &basetypes.Node{ID: "i.ts::C", Kind: basetypes.KindType, Name: "C", Language: "typescript"}
	pm := &basetypes.Node{ID: "i.ts::I.do", Kind: basetypes.KindMethod, Name: "do", Language: "typescript", FilePath: "i.ts", StartLine: 1}
	cm := &basetypes.Node{ID: "i.ts::C.do", Kind: basetypes.KindMethod, Name: "do", Language: "typescript", FilePath: "i.ts", StartLine: 5}
	for _, n := range []*basetypes.Node{parent, child, pm, cm} {
		g.AddNode(n)
	}
	g.AddEdge(&basetypes.Edge{From: pm.ID, To: parent.ID, Kind: basetypes.EdgeMemberOf})
	g.AddEdge(&basetypes.Edge{From: cm.ID, To: child.ID, Kind: basetypes.EdgeMemberOf})
	// Implements with a heuristic origin.
	g.AddEdge(&basetypes.Edge{From: child.ID, To: parent.ID, Kind: basetypes.EdgeImplements, Origin: basetypes.OriginASTInferred})

	r := New(g)
	added := r.InferOverrides()
	if added != 1 {
		t.Fatalf("added=%d", added)
	}
	for _, e := range g.GetOutEdges(cm.ID) {
		if e.Kind == basetypes.EdgeOverrides {
			if e.Origin != basetypes.OriginASTInferred {
				t.Errorf("expected ast_inferred, got %q", e.Origin)
			}
		}
	}
}

// TestInferOverrides_Idempotent runs the pass twice and confirms no
// duplicate edges are emitted.
func TestInferOverrides_Idempotent(t *testing.T) {
	g := graph_memory.New()
	parent := &basetypes.Node{ID: "x.go::P", Kind: basetypes.KindType, Name: "P", Language: "go"}
	child := &basetypes.Node{ID: "x.go::C", Kind: basetypes.KindType, Name: "C", Language: "go"}
	pm := &basetypes.Node{ID: "x.go::P.f", Kind: basetypes.KindMethod, Name: "f", Language: "go"}
	cm := &basetypes.Node{ID: "x.go::C.f", Kind: basetypes.KindMethod, Name: "f", Language: "go"}
	for _, n := range []*basetypes.Node{parent, child, pm, cm} {
		g.AddNode(n)
	}
	g.AddEdge(&basetypes.Edge{From: pm.ID, To: parent.ID, Kind: basetypes.EdgeMemberOf})
	g.AddEdge(&basetypes.Edge{From: cm.ID, To: child.ID, Kind: basetypes.EdgeMemberOf})
	g.AddEdge(&basetypes.Edge{From: child.ID, To: parent.ID, Kind: basetypes.EdgeExtends, Origin: basetypes.OriginASTResolved})

	r := New(g)
	if added := r.InferOverrides(); added != 1 {
		t.Fatalf("first run added=%d", added)
	}
	if added := r.InferOverrides(); added != 0 {
		t.Fatalf("second run should add 0, got %d", added)
	}
}
