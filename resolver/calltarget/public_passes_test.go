package calltarget

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/resolutionmetrics"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/edgededup"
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
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: "value.member", FilePath: "main.go", IsResolved: false}.InitToNodeID()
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
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: local.Name, FilePath: "main.go", IsResolved: false}.InitToNodeID()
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

// TestResolveNativePendingDataflowFact verifies virtual sources detach before graph publication.
func TestResolveNativePendingDataflowFact(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	scopeID, err := scope.BuildScopeID("workspace", "repository", "project")
	if err != nil {
		t.Fatal(err)
	}
	foreignScopeID, err := scope.BuildScopeID("workspace", "repository", "foreign")
	if err != nil {
		t.Fatal(err)
	}
	caller := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Driver", FilePath: "main.go"}
	local := &basetypes.Node{Kind: basetypes.KindLocal, Name: "input", FilePath: "main.go", StartLine: 4}
	target := &basetypes.Node{Kind: basetypes.KindFunction, Name: "accept", FilePath: "main.go"}
	for _, node := range []*basetypes.Node{caller, local, target} {
		node.WorkspaceID, node.RepoPrefix, node.ProjectID, node.ScopeID = "workspace", "repository", "project", scopeID
		node.Language = basetypes.LanguageGo
		node.ID = node.IdentityTarget().NativeNodeID()
		if err := graph.AddNodeContext(ctx, node); err != nil {
			t.Fatal(err)
		}
	}
	if err := graph.AddEdgeContext(ctx, &basetypes.Edge{From: local.ID, To: caller.ID, Kind: basetypes.EdgeMemberOf}); err != nil {
		t.Fatal(err)
	}
	source := basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: local.Name, FilePath: local.FilePath, ScopeID: local.ScopeID}
	source.ID = source.NativeNodeID()
	edge := &basetypes.Edge{From: source.ID, UnresolvedSource: source.Clone(), To: target.ID, Kind: basetypes.EdgeArgOf, SourceFile: local.FilePath, Line: 7,
		Meta: map[string]any{basetypes.MetaCallerCallable: caller.ID}}
	extraction := &basetypes.ExtractionResult{Edges: []*basetypes.Edge{edge}}
	edgededup.DetachPendingDataflowFacts(extraction)
	if len(extraction.Edges) != 0 || len(extraction.PendingDataflowFacts) != 1 {
		t.Fatalf("virtual source was not detached: %+v", extraction)
	}
	fact := extraction.PendingDataflowFacts[0]
	mismatched := basetypes.CloneDataflowFact(fact)
	mismatched.UnresolvedSource.Name = "wrong"
	foreign := basetypes.CloneDataflowFact(fact)
	foreign.UnresolvedSource.ScopeID = foreignScopeID
	foreign.SourceKey = foreign.UnresolvedSource.NativeNodeID()
	foreign.UnresolvedSource.ID = foreign.SourceKey
	remaining, count, err := New(graph).ResolvePendingDataflowFacts(ctx, []basetypes.DataflowFact{mismatched, foreign, fact})
	if err != nil || count != 1 || len(remaining) != 2 || remaining[0].UnresolvedSource.Name != "wrong" || remaining[1].SourceKey != foreign.SourceKey {
		t.Fatalf("pending source resolution: (%+v, %d, %v)", remaining, count, err)
	}
	edges, err := graph_store.ReadOutEdgesStrict(ctx, graph, local.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, materialized := range edges {
		if materialized.Kind == basetypes.EdgeArgOf && materialized.To == target.ID && materialized.UnresolvedSource == nil {
			return
		}
	}
	t.Fatalf("resolved native operand binding missing: %+v", edges)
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
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: "missing", FilePath: "main.go", IsResolved: false}.InitToNodeID()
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
