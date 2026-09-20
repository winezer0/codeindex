package calltarget

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/resolutionmetrics"
	"github.com/winezer0/parser/basetypes"
)

// TestPublicResolverPassesHandleEmptyGraph verifies empty-graph pass boundaries.
func TestPublicResolverPassesHandleEmptyGraph(t *testing.T) {
	ctx := context.Background()
	resolver := New(graph_memory.New())
	passes := []struct {
		name string
		run  func(context.Context) (int, error)
	}{
		{name: "rebind receiver calls", run: resolver.RebindReceiverCalls},
		{name: "synthesize external calls", run: resolver.SynthesizeExternalCalls},
		{name: "infer implements", run: resolver.InferImplements},
		{name: "resolve dynamic dispatch", run: resolver.ResolveDynamicDispatch},
		{name: "resolve speculative dispatch", run: resolver.ResolveSpeculativeDispatch},
		{name: "normalize provenance", run: resolver.NormalizeExternalCallProvenance},
		{name: "bind bare names", run: resolver.BindBareNames},
		{name: "rebind receivers", run: resolver.RebindReceivers},
	}
	for _, pass := range passes {
		t.Run(pass.name, func(t *testing.T) {
			count, err := pass.run(ctx)
			if err != nil || count != 0 {
				t.Fatalf("pass = (%d, %v), want (0, nil)", count, err)
			}
		})
	}
}

// TestResolvePendingDataflowFactsHandlesEmptyInput verifies the public empty-input contract.
func TestResolvePendingDataflowFactsHandlesEmptyInput(t *testing.T) {
	resolver := New(graph_memory.New())
	facts, count, err := resolver.ResolvePendingDataflowFacts(context.Background(), nil)
	if err != nil || count != 0 || len(facts) != 0 {
		t.Fatalf("ResolvePendingDataflowFacts() = (%#v, %d, %v)", facts, count, err)
	}
}

// TestResolvePendingDataflowFactsResolvesSameFileValue verifies non-empty pending materialization.
func TestResolvePendingDataflowFactsResolvesSameFileValue(t *testing.T) {
	graph := graph_memory.New()
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "Driver", FilePath: "main.go"}
	local := &basetypes.Node{ID: "local", Kind: basetypes.KindLocal, Name: "value", FilePath: "main.go", StartLine: 2}
	target := &basetypes.Node{ID: "target", Kind: basetypes.KindParam, Name: "input", FilePath: "main.go"}
	for _, node := range []*basetypes.Node{caller, local, target} {
		if err := graph.AddNodeContext(context.Background(), node); err != nil {
			t.Fatal(err)
		}
	}
	if err := graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: local.ID, To: caller.ID, Kind: basetypes.EdgeMemberOf}); err != nil {
		t.Fatal(err)
	}
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: "value.member", FilePath: "main.go", IsResolved: false}.ToNodeID()
	fact := basetypes.DataflowFact{Kind: basetypes.EdgeArgOf, SourceKey: unresolved, TargetID: target.ID, SourceFile: "main.go", Line: 5, CallerCallable: caller.ID}
	remaining, count, err := New(graph).ResolvePendingDataflowFacts(context.Background(), []basetypes.DataflowFact{fact})
	if err != nil || count != 1 || len(remaining) != 0 {
		t.Fatalf("ResolvePendingDataflowFacts() = (%#v, %d, %v)", remaining, count, err)
	}
	edges, err := graph_store.ReadOutEdgesStrict(context.Background(), graph, local.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(edges) != 2 {
		t.Fatalf("materialized edges = %#v", edges)
	}
	var argument *basetypes.Edge
	for _, edge := range edges {
		if edge.Kind == basetypes.EdgeArgOf {
			argument = edge
		}
	}
	if argument == nil || argument.To != target.ID || argument.Origin != basetypes.OriginASTResolved {
		t.Fatalf("materialized argument edge = %#v", argument)
	}
}

// TestResolvePendingDataflowFactsResolvesSimpleLocalArg verifies a bare local source.
func TestResolvePendingDataflowFactsResolvesSimpleLocalArg(t *testing.T) {
	graph := graph_memory.New()
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "Driver", FilePath: "main.go"}
	local := &basetypes.Node{ID: "local", Kind: basetypes.KindLocal, Name: "complex", FilePath: "main.go", StartLine: 4}
	target := &basetypes.Node{ID: "target", Kind: basetypes.KindFunction, Name: "Sink", FilePath: "main.go"}
	for _, node := range []*basetypes.Node{caller, local, target} {
		if err := graph.AddNodeContext(context.Background(), node); err != nil {
			t.Fatal(err)
		}
	}
	if err := graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: local.ID, To: caller.ID, Kind: basetypes.EdgeMemberOf}); err != nil {
		t.Fatal(err)
	}
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: local.Name, FilePath: "main.go", IsResolved: false}.ToNodeID()
	fact := basetypes.DataflowFact{Kind: basetypes.EdgeArgOf, SourceKey: unresolved, TargetID: target.ID, SourceFile: "main.go", Line: 6, CallerCallable: caller.ID}
	remaining, count, err := New(graph).ResolvePendingDataflowFacts(context.Background(), []basetypes.DataflowFact{fact})
	if err != nil || count != 1 || len(remaining) != 0 {
		t.Fatalf("ResolvePendingDataflowFacts() = (%#v, %d, %v)", remaining, count, err)
	}
	edges, err := graph_store.ReadOutEdgesStrict(context.Background(), graph, local.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !hasEdgeKindTo(edges, basetypes.EdgeArgOf, target.ID) {
		t.Fatalf("materialized simple-local edge = %#v", edges)
	}
}

func hasEdgeKindTo(edges []*basetypes.Edge, kind basetypes.EdgeKind, targetID string) bool {
	for _, edge := range edges {
		if edge != nil && edge.Kind == kind && edge.To == targetID {
			return true
		}
	}
	return false
}

// TestResolvePendingDataflowFactsRetainsUnresolvableFacts verifies conservative fallback.
func TestResolvePendingDataflowFactsRetainsUnresolvableFacts(t *testing.T) {
	graph := graph_memory.New()
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: "missing", FilePath: "main.go", IsResolved: false}.ToNodeID()
	fact := basetypes.DataflowFact{Kind: basetypes.EdgeArgOf, SourceKey: unresolved, TargetID: "missing-target", SourceFile: "main.go"}
	remaining, count, err := New(graph).ResolvePendingDataflowFacts(context.Background(), []basetypes.DataflowFact{fact})
	if err != nil || count != 0 || len(remaining) != 1 || remaining[0].SourceKey != unresolved {
		t.Fatalf("ResolvePendingDataflowFacts() = (%#v, %d, %v)", remaining, count, err)
	}
}

// TestPublicResolverBoundaryMethods verifies nil-safe setters and metrics readers.
func TestPublicResolverBoundaryMethods(t *testing.T) {
	var nilResolver *Resolver
	nilResolver.SetCallFilter(nil)
	resolver := New(graph_memory.New())
	resolver.SetWorkspaceMembership(nil)
	resolver.SetLSPHelper(struct{}{})
	resolver.SetGraph(nil)
	if resolver.Graph() == nil {
		t.Fatal("SetGraph(nil) replaced the active graph")
	}
	if _, err := resolutionmetrics.Measure(nil, graph_memory.New(), 0); err == nil {
		t.Fatal("resolutionmetrics.Measure() accepted a failing reader")
	}
}
