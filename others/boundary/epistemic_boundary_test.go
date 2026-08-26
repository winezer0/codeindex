package boundary

import (
	"context"
	"errors"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestBoundaryQueriesRejectNilContext(t *testing.T) {
	g := boundaryGraph()
	if _, err := CalleeBoundaries(nil, g, []string{"A"}, 1); !errors.Is(err, graph_store.ErrNilContext) {
		t.Fatalf("CalleeBoundaries(nil) error = %v, want ErrNilContext", err)
	}
	if _, err := CallerBoundaries(nil, g, []string{"A"}, 1); !errors.Is(err, graph_store.ErrNilContext) {
		t.Fatalf("CallerBoundaries(nil) error = %v, want ErrNilContext", err)
	}
}

func mustCalleeBoundaries(t *testing.T, g *graph_memory.Graph, ids []string, depth int) []EpistemicBoundary {
	t.Helper()
	got, err := CalleeBoundaries(context.Background(), g, ids, depth)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func mustCallerBoundaries(t *testing.T, g *graph_memory.Graph, ids []string, depth int) []EpistemicBoundary {
	t.Helper()
	got, err := CallerBoundaries(context.Background(), g, ids, depth)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func boundaryGraph() *graph_memory.Graph {
	g := graph_memory.New()
	for _, id := range []string{"A", "B", "C"} {
		g.AddNodeContext(context.Background(), &basetypes.Node{ID: id, Kind: basetypes.KindMethod, Name: id})
	}
	// A implements an interface method → caller-side dispatch boundary.
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "A", To: "iface::I.M", Kind: basetypes.EdgeImplements, Origin: basetypes.OriginASTResolved})
	// B calls an unresolved (dynamic-dispatch) target → callee-side floor.
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "B", To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "handler", IsResolved: false}.ToNodeID(), Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred})
	// C calls a stdlib stub → listed but not floor-making.
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "C", To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Language: "go", Name: "Println", PkgName: "fmt", IsResolved: true}.ToNodeID(), Kind: basetypes.EdgeCalls, TargetModuleClass: basetypes.ModuleStandardLibrary, ResolutionState: basetypes.ResolutionExternal, Origin: basetypes.OriginASTResolved})
	return g
}

func TestCalleeBoundaries(t *testing.T) {
	g := boundaryGraph()
	bs := mustCalleeBoundaries(t, g, []string{"B", "C"}, 0)
	if len(bs) != 2 {
		t.Fatalf("expected 2 callee boundaries, got %d: %+v", len(bs), bs)
	}
	byReason := map[BoundaryReason]EpistemicBoundary{}
	for _, b := range bs {
		byReason[b.Reason] = b
		if b.Direction != "callees" {
			t.Errorf("expected callees direction, got %s", b.Direction)
		}
	}
	if d, ok := byReason[BoundaryDynamicDispatch]; !ok || d.Target != "handler" {
		t.Errorf("expected dynamic_dispatch boundary on 'handler', got %+v", byReason)
	}
	if _, ok := byReason[BoundaryStub]; !ok {
		t.Errorf("expected stub boundary for stdlib call, got %+v", byReason)
	}
}

func TestCallerBoundaries(t *testing.T) {
	g := boundaryGraph()
	bs := mustCallerBoundaries(t, g, []string{"A"}, 0)
	if len(bs) != 1 {
		t.Fatalf("expected 1 caller boundary, got %d: %+v", len(bs), bs)
	}
	b := bs[0]
	if b.Reason != BoundaryInterfaceDispatch || b.Direction != "callers" {
		t.Errorf("unexpected boundary: %+v", b)
	}
	// A method that implements nothing has no caller boundary.
	if got := mustCallerBoundaries(t, g, []string{"B"}, 0); len(got) != 0 {
		t.Errorf("expected no boundary for non-implementing node, got %+v", got)
	}
}

func TestLowerBoundCaveat(t *testing.T) {
	cases := []struct {
		name string
		bs   []EpistemicBoundary
		want bool
	}{
		{"empty", nil, false},
		{"dynamic", []EpistemicBoundary{{Reason: BoundaryDynamicDispatch}}, true},
		{"interface", []EpistemicBoundary{{Reason: BoundaryInterfaceDispatch}}, true},
		{"stub only", []EpistemicBoundary{{Reason: BoundaryStub}}, false},
		{"external only", []EpistemicBoundary{{Reason: BoundaryExternal}}, false},
		{"mixed", []EpistemicBoundary{{Reason: BoundaryStub}, {Reason: BoundaryDynamicDispatch}}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := LowerBoundCaveat(tc.bs); got != tc.want {
				t.Errorf("LowerBoundCaveat = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestClassifyDroppedTarget(t *testing.T) {
	cases := []struct {
		target      string
		moduleClass basetypes.ModuleClass
		state       basetypes.ResolutionState
		kind        basetypes.EdgeKind
		reason      BoundaryReason
		ok          bool
	}{
		{basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Foo", IsResolved: false}.ToNodeID(), basetypes.ModuleUnknown, basetypes.ResolutionUnresolved, basetypes.EdgeCalls, BoundaryDynamicDispatch, true},
		{basetypes.ToNode{NodeKind: basetypes.KindFunction, Language: "go", Name: "Println", PkgName: "fmt", IsResolved: true}.ToNodeID(), basetypes.ModuleStandardLibrary, basetypes.ResolutionExternal, basetypes.EdgeCalls, BoundaryStub, true},
		{"pkg/x.go::Real", basetypes.ModuleLocalProject, basetypes.ResolutionResolved, basetypes.EdgeCalls, "", false},
	}
	for _, tc := range cases {
		reason, ok := ClassifyDroppedTarget(tc.target, tc.moduleClass, tc.state, tc.kind)
		if ok != tc.ok || reason != tc.reason {
			t.Errorf("ClassifyDroppedTarget(%q) = (%q,%v), want (%q,%v)", tc.target, reason, ok, tc.reason, tc.ok)
		}
	}
}
