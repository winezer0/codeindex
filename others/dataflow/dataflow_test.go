package dataflow

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
)

func newGraphWithNodes(ids ...string) *graph_memory.Graph {
	g := graph_memory.New()
	for _, id := range ids {
		g.AddNodeContext(context.Background(), &basetypes.Node{
			ID:       id,
			Kind:     basetypes.KindFunction,
			Name:     id,
			FilePath: "test.go",
		})
	}
	return g
}

func addEdge(g *graph_memory.Graph, kind basetypes.EdgeKind, from, to string) {
	g.AddEdgeContext(context.Background(), &basetypes.Edge{
		From:       from,
		To:         to,
		Kind:       kind,
		SourceFile: "test.go",
		Origin:     basetypes.OriginASTResolved,
	})
}

func TestEngine_FlowBetween_Direct(t *testing.T) {
	g := newGraphWithNodes("A", "B")
	addEdge(g, basetypes.EdgeValueFlow, "A", "B")
	e := New(g)
	paths := mustFlow(t, e, "A", "B", 0, 0)
	if len(paths) != 1 {
		t.Fatalf("expected 1 path, got %d", len(paths))
	}
	if paths[0].Length() != 1 || paths[0].IDs[0] != "A" || paths[0].IDs[1] != "B" {
		t.Errorf("unexpected path: %+v", paths[0])
	}
	if paths[0].Confidence <= 0 || paths[0].Confidence > 1 {
		t.Errorf("confidence out of range: %v", paths[0].Confidence)
	}
}

func TestEngine_FlowBetween_UsesSharedConfidencePolicy(t *testing.T) {
	g := newGraphWithNodes("A", "B", "C")
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "A", To: "B", Kind: basetypes.EdgeValueFlow, Origin: basetypes.OriginTextMatched})
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "B", To: "C", Kind: basetypes.EdgeValueFlow, Origin: basetypes.OriginASTResolved})
	e := New(g)
	strict, err := e.FlowBetweenWithConfidenceContext(context.Background(), "A", "C", 3, 5, graphquery.ConfidenceFilter{MinConfidence: 0.9})
	if err != nil {
		t.Fatalf("strict flow: %v", err)
	}
	if len(strict) != 0 {
		t.Fatalf("strict flow = %+v, want no path below OriginScore threshold", strict)
	}
	allowed, err := e.FlowBetweenWithConfidenceContext(context.Background(), "A", "C", 3, 5, graphquery.ConfidenceFilter{AllowedOrigins: []string{basetypes.OriginTextMatched, basetypes.OriginASTResolved}})
	if err != nil {
		t.Fatalf("origin-filtered flow: %v", err)
	}
	if len(allowed) != 1 || allowed[0].Confidence != basetypes.OriginScore(basetypes.OriginTextMatched)*basetypes.OriginScore(basetypes.OriginASTResolved) {
		t.Fatalf("origin-filtered flow = %+v, want one derived path", allowed)
	}
}

func TestEngine_FlowBetween_MultiHop(t *testing.T) {
	g := newGraphWithNodes("A", "B", "C", "D")
	addEdge(g, basetypes.EdgeValueFlow, "A", "B")
	addEdge(g, basetypes.EdgeArgOf, "B", "C")
	addEdge(g, basetypes.EdgeReturnsTo, "C", "D")
	e := New(g)
	paths := mustFlow(t, e, "A", "D", 0, 0)
	if len(paths) != 1 {
		t.Fatalf("expected 1 path, got %d: %+v", len(paths), paths)
	}
	if paths[0].Length() != 3 {
		t.Errorf("unexpected length: %d", paths[0].Length())
	}
}

func TestEngine_FlowBetween_NoPath(t *testing.T) {
	g := newGraphWithNodes("A", "B", "C")
	addEdge(g, basetypes.EdgeValueFlow, "A", "B")
	e := New(g)
	paths := mustFlow(t, e, "A", "C", 0, 0)
	if len(paths) != 0 {
		t.Errorf("expected no paths, got %+v", paths)
	}
}

func TestEngine_FlowBetween_DepthBound(t *testing.T) {
	// 5-hop chain: A → B → C → D → E → F
	g := newGraphWithNodes("A", "B", "C", "D", "E", "F")
	addEdge(g, basetypes.EdgeValueFlow, "A", "B")
	addEdge(g, basetypes.EdgeValueFlow, "B", "C")
	addEdge(g, basetypes.EdgeValueFlow, "C", "D")
	addEdge(g, basetypes.EdgeValueFlow, "D", "E")
	addEdge(g, basetypes.EdgeValueFlow, "E", "F")
	e := New(g)
	paths := mustFlow(t, e, "A", "F", 3, 0)
	if len(paths) != 0 {
		t.Errorf("max_depth=3 should not reach F at hop 5, got %+v", paths)
	}
	paths = mustFlow(t, e, "A", "F", 5, 0)
	if len(paths) != 1 {
		t.Errorf("max_depth=5 should reach F, got %+v", paths)
	}
}

func TestEngine_FlowBetween_MultiplePaths(t *testing.T) {
	// Diamond:  A → B → D
	//           A → C → D
	g := newGraphWithNodes("A", "B", "C", "D")
	addEdge(g, basetypes.EdgeValueFlow, "A", "B")
	addEdge(g, basetypes.EdgeValueFlow, "B", "D")
	addEdge(g, basetypes.EdgeValueFlow, "A", "C")
	addEdge(g, basetypes.EdgeValueFlow, "C", "D")
	e := New(g)
	paths := mustFlow(t, e, "A", "D", 0, 0)
	if len(paths) != 2 {
		t.Fatalf("expected 2 paths through diamond, got %d: %+v", len(paths), paths)
	}
}

func TestEngine_FlowBetween_IgnoresNonDataflow(t *testing.T) {
	g := newGraphWithNodes("A", "B")
	// Calls is not a dataflow edge; the BFS must skip it.
	addEdge(g, basetypes.EdgeCalls, "A", "B")
	e := New(g)
	if got := mustFlow(t, e, "A", "B", 0, 0); len(got) != 0 {
		t.Errorf("expected no paths on call-only graph, got %+v", got)
	}
}

func TestEngine_FlowBetween_SelfPath(t *testing.T) {
	g := newGraphWithNodes("A")
	e := New(g)
	paths := mustFlow(t, e, "A", "A", 0, 0)
	if len(paths) != 1 || len(paths[0].IDs) != 1 {
		t.Errorf("expected one trivial self-path, got %+v", paths)
	}
}

func TestEngine_TaintPaths_PatternMatch(t *testing.T) {
	g := graph_memory.New()
	addNamedFunc := func(id, name string) {
		g.AddNodeContext(context.Background(), &basetypes.Node{
			ID:       id,
			Kind:     basetypes.KindFunction,
			Name:     name,
			FilePath: "test.go",
		})
	}
	addNamedFunc("pkg.GetEnv", "GetEnv")
	addNamedFunc("pkg.Mid", "mid")
	addNamedFunc("pkg.DBQuery", "DBQuery")
	addEdge(g, basetypes.EdgeValueFlow, "pkg.GetEnv", "pkg.Mid")
	addEdge(g, basetypes.EdgeArgOf, "pkg.Mid", "pkg.DBQuery")

	e := New(g)
	src := ParsePattern("name:Env")
	sink := ParsePattern("name:Query")
	findings := mustTaint(t, e, src, sink, 0, 0)
	if len(findings) != 1 {
		t.Fatalf("expected 1 finding, got %d: %+v", len(findings), findings)
	}
	f := findings[0]
	if f.Source.ID != "pkg.GetEnv" || f.Sink.ID != "pkg.DBQuery" {
		t.Errorf("unexpected pair: %s → %s", f.Source.ID, f.Sink.ID)
	}
	if len(f.Paths) == 0 {
		t.Errorf("path missing on finding")
	}
}

func TestEngine_TaintPaths_RanksByLength(t *testing.T) {
	g := graph_memory.New()
	for _, name := range []string{"src1", "src2", "mid", "sink"} {
		g.AddNodeContext(context.Background(), &basetypes.Node{
			ID: name, Kind: basetypes.KindFunction, Name: name, FilePath: "t.go",
		})
	}
	// src1 → sink (1 hop)
	addEdge(g, basetypes.EdgeValueFlow, "src1", "sink")
	// src2 → mid → sink (2 hops)
	addEdge(g, basetypes.EdgeValueFlow, "src2", "mid")
	addEdge(g, basetypes.EdgeValueFlow, "mid", "sink")

	e := New(g)
	src := ParsePattern("name:src")
	sink := ParsePattern("exact:sink")
	findings := mustTaint(t, e, src, sink, 0, 0)
	if len(findings) != 2 {
		t.Fatalf("expected 2 findings, got %d", len(findings))
	}
	if findings[0].Source.ID != "src1" {
		t.Errorf("expected src1 first (1 hop), got %s", findings[0].Source.ID)
	}
}

func TestParsePattern_Combined(t *testing.T) {
	p := ParsePattern("name:foo kind:method")
	if p.Empty() {
		t.Fatal("pattern should match")
	}
	matchNode := func(name string, kind basetypes.NodeKind) bool {
		return p.matches(&basetypes.Node{Name: name, Kind: kind})
	}
	if !matchNode("foobar", basetypes.KindMethod) {
		t.Error("foobar method should match")
	}
	if matchNode("foobar", basetypes.KindFunction) {
		t.Error("function should not match kind:method clause")
	}
	if matchNode("baz", basetypes.KindMethod) {
		t.Error("baz should not match name:foo clause")
	}
}

func TestParsePattern_Exact(t *testing.T) {
	p := ParsePattern("exact:Foo")
	matchNode := func(name string) bool {
		return p.matches(&basetypes.Node{Name: name, Kind: basetypes.KindFunction})
	}
	if !matchNode("Foo") {
		t.Error("exact match must hit Foo")
	}
	if matchNode("FooBar") {
		t.Error("exact match must not hit FooBar")
	}
}

func TestParsePattern_Path(t *testing.T) {
	p := ParsePattern("path:cmd/ name:main")
	matchNode := func(name, path string) bool {
		return p.matches(&basetypes.Node{Name: name, FilePath: path, Kind: basetypes.KindFunction})
	}
	if !matchNode("main", "cmd/server/main.go") {
		t.Error("cmd/server/main.go::main should match")
	}
	if matchNode("main", "internal/server/main.go") {
		t.Error("internal path should not match cmd/ prefix")
	}
}
