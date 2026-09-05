package dataflow

import (
	"context"
	"errors"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// refineFixtureSrc is the function the refinement tests reason
// about. Binding sites (snippet lines):
//
//	line 1: func F(a int) int   — param a
//	line 2: b := a              — local b@+2 (consumes a)
//	line 3: c := b              — local c@+3 (consumes the live b)
//	line 4: b = 99              — kills b@+2
//	line 5: d := b              — local d@+5 (consumes the NEW b, not b@+2)
//	line 6: return d
const refineFixtureSrc = `func F(a int) int {
	b := a
	c := b
	b = 99
	d := b
	return d
}`
const refineOwner = "main.go::F"

var (
	refineParamA = testBindingID(basetypes.KindParam, "a", 1)
	refineLocalB = testBindingID(basetypes.KindLocal, "b", 2)
	refineLocalC = testBindingID(basetypes.KindLocal, "c", 3)
	refineLocalD = testBindingID(basetypes.KindLocal, "d", 5)
)

func testBindingID(kind basetypes.NodeKind, name string, line int) string {
	return basetypes.ToNode{NodeKind: kind, Name: name, FilePath: "main.go", StartLine: line, IsResolved: true}.ToNodeID()
}

// refineGraph wires the binding nodes and value_flow edges. The
// b@+2 → d@+5 edge is deliberately stale: by line 5 the b binding
// from line 2 has been overwritten, so the reaching-definitions
// other must prune it.
func refineGraph(t *testing.T) *graph_memory.Graph {
	t.Helper()
	g := graph_memory.New()
	g.AddNodeContext(context.Background(), &basetypes.Node{
		ID: refineOwner, Kind: basetypes.KindFunction, Name: "F",
		FilePath: "main.go", Language: "go", StartLine: 1, EndLine: 7,
	})
	add := func(id string, kind basetypes.NodeKind, name string, line int) {
		g.AddNodeContext(context.Background(), &basetypes.Node{
			ID: id, Kind: kind, Name: name,
			FilePath: "main.go", Language: "go", StartLine: line, EndLine: line,
		})
	}
	add(refineParamA, basetypes.KindParam, "a", 1)
	add(refineLocalB, basetypes.KindLocal, "b", 2)
	add(refineLocalC, basetypes.KindLocal, "c", 3)
	add(refineLocalD, basetypes.KindLocal, "d", 5)
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: refineParamA, To: refineOwner, Kind: basetypes.EdgeParamOf})
	for _, localID := range []string{refineLocalB, refineLocalC, refineLocalD} {
		g.AddEdgeContext(context.Background(), &basetypes.Edge{From: localID, To: refineOwner, Kind: basetypes.EdgeMemberOf})
	}
	flow := func(from, to string, line int) {
		g.AddEdgeContext(context.Background(), &basetypes.Edge{
			From: from, To: to, Kind: basetypes.EdgeValueFlow,
			SourceFile: "main.go", Line: line, Origin: basetypes.OriginASTResolved,
		})
	}
	// True flows.
	flow(refineParamA, refineLocalB, 2)
	flow(refineLocalB, refineLocalC, 3)
	// Stale flow: b@+2 cannot reach d@+5 (b reassigned at line 4).
	flow(refineLocalB, refineLocalD, 5)
	return g
}
func fixtureResolver(t *testing.T, calls *int) SourceResolver {
	return func(fn *basetypes.Node) (FuncSource, error) {
		if calls != nil {
			*calls++
		}
		if fn.ID != refineOwner {
			return FuncSource{}, errors.New("unknown function")
		}
		return FuncSource{Src: []byte(refineFixtureSrc), StartLine: 1}, nil
	}
}
func TestRefinerConfirmsTrueFlow(t *testing.T) {
	g := refineGraph(t)
	e := New(g).WithRefiner(NewRefiner(g, fixtureResolver(t, nil), 0))
	paths := mustFlow(t, e, refineParamA, refineLocalB, 0, 0)
	if len(paths) != 1 || paths[0].Length() != 1 {
		t.Fatalf("expected one single-hop path, got %+v", paths)
	}
	step := paths[0].Edges[0]
	if step.Refined != RefinedConfirmed {
		t.Errorf("param→local flow should be confirmed, got %q", step.Refined)
	}
}
func TestRefinerConfirmsChainedFlow(t *testing.T) {
	g := refineGraph(t)
	e := New(g).WithRefiner(NewRefiner(g, fixtureResolver(t, nil), 0))
	paths := mustFlow(t, e, refineLocalB, refineLocalC, 0, 0)
	if len(paths) != 1 {
		t.Fatalf("expected one path, got %+v", paths)
	}
	if got := paths[0].Edges[0].Refined; got != RefinedConfirmed {
		t.Errorf("live local→local flow should be confirmed, got %q", got)
	}
}
func TestRefinerPrunesStaleFlow(t *testing.T) {
	g := refineGraph(t)
	e := New(g).WithRefiner(NewRefiner(g, fixtureResolver(t, nil), 0))
	paths := mustFlow(t, e, refineLocalB, refineLocalD, 0, 0)
	if len(paths) != 1 {
		t.Fatalf("expected one path, got %+v", paths)
	}
	step := paths[0].Edges[0]
	if step.Refined != RefinedPruned {
		t.Errorf("stale flow (b reassigned before d := b) should be pruned, got %q", step.Refined)
	}
	// Pruning must cost confidence relative to the unrefined run.
	plain := mustFlow(t, New(g), refineLocalB, refineLocalD, 0, 0)
	if !(paths[0].Confidence < plain[0].Confidence) {
		t.Errorf("pruned path confidence %v must drop below unrefined %v",
			paths[0].Confidence, plain[0].Confidence)
	}
}
func TestRefinerRanksConfirmedAbovePruned(t *testing.T) {
	// Two same-length paths from b@+2 to a common sink — one through
	// the live binding c@+3, one through the stale hop to d@+5. After
	// refinement the pruned path's confidence drops, so the confirmed
	// route must rank first.
	g := refineGraph(t)
	g.AddNodeContext(context.Background(), &basetypes.Node{
		ID: "main.go::Sink", Kind: basetypes.KindFunction, Name: "Sink",
		FilePath: "main.go", Language: "go", StartLine: 20, EndLine: 22,
	})
	for _, from := range []string{refineLocalC, refineLocalD} {
		g.AddEdgeContext(context.Background(), &basetypes.Edge{
			From: from, To: "main.go::Sink", Kind: basetypes.EdgeValueFlow,
			SourceFile: "main.go", Origin: basetypes.OriginASTResolved,
		})
	}
	e := New(g).WithRefiner(NewRefiner(g, fixtureResolver(t, nil), 0))
	paths := mustFlow(t, e, refineLocalB, "main.go::Sink", 0, 0)
	if len(paths) != 2 {
		t.Fatalf("expected two competing paths, got %+v", paths)
	}
	first, second := paths[0], paths[1]
	if first.Edges[0].Refined != RefinedConfirmed {
		t.Errorf("top-ranked path must start with the confirmed hop, got %q (path %v)", first.Edges[0].Refined, first.IDs)
	}
	if second.Edges[0].Refined != RefinedPruned {
		t.Errorf("second path must carry the pruned marker, got %q (path %v)", second.Edges[0].Refined, second.IDs)
	}
	if !(first.Confidence > second.Confidence) {
		t.Errorf("confirmed path confidence %v must beat pruned %v", first.Confidence, second.Confidence)
	}
}

// 绑定 ID 带有 `@<position>` 后缀的参数（每个非 Go 提取器都会生成的形式）
// 仍必须锚定到 CFG 的 param 语句上，以便跳转被优化，而非静默跳过。
func TestRefinerConfirmsPositionalParamFlow(t *testing.T) {
	g := graph_memory.New()
	owner := "shape.go::F"
	g.AddNodeContext(context.Background(), &basetypes.Node{
		ID: owner, Kind: basetypes.KindFunction, Name: "F",
		FilePath: "shape.go", Language: "go", StartLine: 1, EndLine: 4,
	})
	// Param ID with a positional disambiguator, as Python/TS/etc emit.
	paramID := basetypes.ToNode{NodeKind: basetypes.KindParam, Name: "a", FilePath: "shape.go", StartLine: 1, IsResolved: true}.ToNodeID()
	localID := basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: "b", FilePath: "shape.go", StartLine: 2, IsResolved: true}.ToNodeID()
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: paramID, Kind: basetypes.KindParam, Name: "a", FilePath: "shape.go", Language: "go", StartLine: 1, EndLine: 1})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: localID, Kind: basetypes.KindLocal, Name: "b", FilePath: "shape.go", Language: "go", StartLine: 2, EndLine: 2})
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: paramID, To: localID, Kind: basetypes.EdgeValueFlow, SourceFile: "shape.go", Line: 2, Origin: basetypes.OriginASTResolved})
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: paramID, To: owner, Kind: basetypes.EdgeParamOf})
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: localID, To: owner, Kind: basetypes.EdgeMemberOf})
	resolve := func(fn *basetypes.Node) (FuncSource, error) {
		return FuncSource{Src: []byte("func F(a int) int {\n\tb := a\n\treturn b\n}"), StartLine: 1}, nil
	}
	e := New(g).WithRefiner(NewRefiner(g, resolve, 0))
	paths := mustFlow(t, e, paramID, localID, 0, 0)
	if len(paths) != 1 {
		t.Fatalf("expected one path, got %+v", paths)
	}
	if got := paths[0].Edges[0].Refined; got != RefinedConfirmed {
		t.Errorf("positional-param flow must be confirmed, got %q (the @0 suffix must be stripped)", got)
	}
}

// 比竞争剪枝路径更长的已确认路径仍必须排在其前面：当长度是主要排序键时，
// 仅靠置信度降级无法将剪枝跳转移至更短的已确认路径之前，因此剪枝路径必须绝对下沉。
func TestRefinerSinksPrunedBelowLongerConfirmed(t *testing.T) {
	// Reuse the fixture's stale b@+2 → d@+5 hop (pruned, 1 hop) and
	// build a longer confirmed route a → b → c → sink (3 hops) to the
	// same sink, so the pruned path is strictly shorter.
	g := refineGraph(t)
	g.AddNodeContext(context.Background(), &basetypes.Node{
		ID: "main.go::Sink", Kind: basetypes.KindFunction, Name: "Sink",
		FilePath: "main.go", Language: "go", StartLine: 20, EndLine: 22,
	})
	// Shorter pruned route: b@+2 → d@+5 → Sink (2 hops, first hop pruned).
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: refineLocalD, To: "main.go::Sink", Kind: basetypes.EdgeValueFlow, SourceFile: "main.go", Origin: basetypes.OriginASTResolved})
	// Longer confirmed route: b@+2 → c@+3 → Sink (2 hops) — but make it
	// genuinely longer by routing through an extra confirmed local.
	// c@+3 is live, so b→c is confirmed; c→Sink is out of scope
	// (unmarked, not pruned). Add an intermediate to force length 3.
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "main.go::Mid", Kind: basetypes.KindFunction, Name: "Mid", FilePath: "main.go", Language: "go", StartLine: 15, EndLine: 16})
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: refineLocalC, To: "main.go::Mid", Kind: basetypes.EdgeValueFlow, SourceFile: "main.go", Origin: basetypes.OriginASTResolved})
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "main.go::Mid", To: "main.go::Sink", Kind: basetypes.EdgeValueFlow, SourceFile: "main.go", Origin: basetypes.OriginASTResolved})
	e := New(g).WithRefiner(NewRefiner(g, fixtureResolver(t, nil), 0))
	paths := mustFlow(t, e, refineLocalB, "main.go::Sink", 0, 0)
	if len(paths) < 2 {
		t.Fatalf("expected at least two competing paths, got %+v", paths)
	}
	// The shortest path is the 2-hop pruned route; the confirmed route
	// is 3 hops. Despite being longer, the confirmed path must rank
	// first because the pruned path sinks.
	top := paths[0]
	if hasPrunedHop(top) {
		t.Errorf("top-ranked path must not be the pruned one; got pruned path %v ranked first", top.IDs)
	}
	// And the pruned path must still be present, just demoted.
	sawPruned := false
	for _, p := range paths {
		if hasPrunedHop(p) {
			sawPruned = true
		}
	}
	if !sawPruned {
		t.Fatalf("the pruned path must remain in the result set (demoted, not dropped): %+v", paths)
	}
}
func TestRefinerCachesPerFunctionCFG(t *testing.T) {
	g := refineGraph(t)
	calls := 0
	e := New(g).WithRefiner(NewRefiner(g, fixtureResolver(t, &calls), 0))
	// Two hops inside the same function: a→b→c. One CFG build.
	paths := mustFlow(t, e, refineParamA, refineLocalC, 0, 0)
	if len(paths) != 1 || paths[0].Length() != 2 {
		t.Fatalf("expected one two-hop path, got %+v", paths)
	}
	if calls != 1 {
		t.Errorf("CFG source resolved %d times, want 1 (cached per function)", calls)
	}
	for _, step := range paths[0].Edges {
		if step.Refined != RefinedConfirmed {
			t.Errorf("hop %s→%s should be confirmed, got %q", step.From, step.To, step.Refined)
		}
	}
}
func TestRefinerLeavesOutOfScopeHopsUnmarked(t *testing.T) {
	// Function-level nodes are out
	// of refinement scope and stay unmarked.
	g := graph_memory.New()
	for _, id := range []string{"A", "B"} {
		g.AddNodeContext(context.Background(), &basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: id, FilePath: "x.go", Language: "go", StartLine: 1, EndLine: 2})
	}
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "A", To: "B", Kind: basetypes.EdgeValueFlow, SourceFile: "x.go", Origin: basetypes.OriginASTResolved})
	resolverCalls := 0
	e := New(g).WithRefiner(NewRefiner(g, fixtureResolver(t, &resolverCalls), 0))
	paths := mustFlow(t, e, "A", "B", 0, 0)
	if len(paths) != 1 {
		t.Fatalf("expected one path, got %+v", paths)
	}
	if got := paths[0].Edges[0].Refined; got != "" {
		t.Errorf("cross-symbol hop must stay unmarked, got %q", got)
	}
	if resolverCalls != 0 {
		t.Errorf("out-of-scope hops must not trigger CFG builds (%d calls)", resolverCalls)
	}
}
func TestRefinerSurvivesResolverFailure(t *testing.T) {
	g := refineGraph(t)
	failing := func(fn *basetypes.Node) (FuncSource, error) {
		return FuncSource{}, errors.New("disk gone")
	}
	e := New(g).WithRefiner(NewRefiner(g, failing, 0))
	paths := mustFlow(t, e, refineParamA, refineLocalB, 0, 0)
	if len(paths) != 1 {
		t.Fatalf("paths must survive resolver failure, got %+v", paths)
	}
	if got := paths[0].Edges[0].Refined; got != "" {
		t.Errorf("unresolvable source must leave hops unmarked, got %q", got)
	}
}
func TestBindingName(t *testing.T) {
	cases := []struct {
		id   string
		name string
		ok   bool
	}{
		{testBindingID(basetypes.KindLocal, "x", 3), "x", true},
		{testBindingID(basetypes.KindParam, "in", 1), "in", true},
		{"f.go::F", "", false},
		{"UNRS::X", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		name, ok := bindingName(c.id)
		if name != c.name || ok != c.ok {
			t.Errorf("bindingName(%q) = (%q,%v), want (%q,%v)", c.id, name, ok, c.name, c.ok)
		}
	}
}
