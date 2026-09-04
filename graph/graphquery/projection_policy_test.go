package graphquery

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

func TestQueryPolicyProjectsRouteOnlyWhenEnabled(t *testing.T) {
	graph := graph_memory.New()
	route := &basetypes.Node{ID: "route", Kind: basetypes.KindContract, Meta: map[string]any{basetypes.MetaContractType: "http"}}
	handler := &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction}
	sink := &basetypes.Node{ID: "sink", Kind: basetypes.KindFunction}
	for _, node := range []*basetypes.Node{route, handler, sink} {
		graph.AddNodeContext(context.Background(), node)
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "handler", To: "route", Kind: basetypes.EdgeProvides})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "handler", To: "sink", Kind: basetypes.EdgeCalls})
	without := mustQueryEngine(t, graph)
	result, err := without.QueryContext(context.Background(), QueryRequest{
		Starts: []string{"route"}, Targets: []string{"sink"}, Direction: DirectionBidirectional,
		Policy: Policy{Budget: Budget{MaxDepth: 3}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeRouteToHandler, basetypes.EdgeCalls}},
	})
	if err != nil || len(result.Paths) != 0 {
		t.Fatalf("route-disabled result = %+v, error = %v", result, err)
	}
	result, err = without.QueryContext(context.Background(), QueryRequest{
		Starts: []string{"route"}, Targets: []string{"sink"}, Direction: DirectionBidirectional,
		Policy: Policy{Budget: Budget{MaxDepth: 3}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeRouteToHandler, basetypes.EdgeCalls}, IncludeRouteHandlers: true},
	})
	if err != nil || len(result.Paths) != 1 || result.Paths[0].Edges[0].Kind != basetypes.EdgeRouteToHandler {
		t.Fatalf("route-enabled result = %+v, error = %v", result, err)
	}
}
func TestRouteProjectionRecognizesParserEventAndSynthesizedContract(t *testing.T) {
	for _, route := range []*basetypes.Node{
		{ID: "route", Kind: basetypes.KindEvent, Meta: map[string]any{basetypes.MetaEventKind: basetypes.EventKindRoute}},
		{ID: "route", Kind: basetypes.KindContract, Meta: map[string]any{basetypes.MetaType: basetypes.ContractHTTP}},
	} {
		graph := graph_memory.New()
		graph.AddNodeContext(context.Background(), route)
		graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction})
		graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "handler", To: "route", Kind: basetypes.EdgeProvides})
		result, err := mustQueryEngine(t, graph).QueryContext(context.Background(), QueryRequest{
			Starts: []string{"route"}, Targets: []string{"handler"},
			Policy: Policy{Budget: Budget{MaxDepth: 1}, Profile: basetypes.FlowCall},
		})
		if err != nil || len(result.Paths) != 1 || result.Paths[0].Edges[0].Kind != basetypes.EdgeRouteToHandler {
			t.Fatalf("route kind %s result = %+v, error = %v", route.Kind, result, err)
		}
	}
}

// TestRouteProjectionDeduplicatesRepeatedProvides verifies dynamic edges are not duplicated.
func TestRouteProjectionDeduplicatesRepeatedProvides(t *testing.T) {
	edges := []*basetypes.Edge{
		{From: "handler", To: "route", Kind: basetypes.EdgeProvides},
		{From: "handler", To: "route", Kind: basetypes.EdgeProvides, Origin: basetypes.OriginASTInferred},
	}
	projected := projectRouteEdges(edges, "route")
	if len(projected) != 1 || projected[0].Kind != basetypes.EdgeRouteToHandler {
		t.Fatalf("projected edges = %#v", projected)
	}
}

// TestDerivedProjectorDeduplicatesLogicalEdges keeps one edge per projection identity.
func TestDerivedProjectorDeduplicatesLogicalEdges(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	for _, node := range []*basetypes.Node{
		{ID: "fn", Kind: basetypes.KindFunction},
		{ID: "field", Kind: basetypes.KindField},
		{ID: "callee", Kind: basetypes.KindFunction},
		{ID: "iface", Kind: basetypes.KindType},
		{ID: "test-a", Kind: basetypes.KindFunction},
		{ID: "test-b", Kind: basetypes.KindFunction},
	} {
		if err := graph.AddNodeContext(ctx, node); err != nil {
			t.Fatal(err)
		}
	}
	for _, edge := range []*basetypes.Edge{
		{From: "fn", To: "field", Kind: basetypes.EdgeReads, SourceFile: "a.go", Line: 1},
		{From: "fn", To: "field", Kind: basetypes.EdgeWrites, SourceFile: "b.go", Line: 2},
		{From: "fn", To: "callee", Kind: basetypes.EdgeCalls, CrossRepo: true, SourceFile: "a.go", Line: 3},
		{From: "fn", To: "callee", Kind: basetypes.EdgeCalls, CrossRepo: true, SourceFile: "b.go", Line: 4},
		{From: "fn", To: "iface", Kind: basetypes.EdgeImplements, CrossRepo: true, SourceFile: "a.go", Line: 5},
		{From: "fn", To: "iface", Kind: basetypes.EdgeImplements, CrossRepo: true, SourceFile: "b.go", Line: 6},
		{From: "test-a", To: "fn", Kind: basetypes.EdgeTests, SourceFile: "test_a.go", Line: 1},
		{From: "test-a", To: "fn", Kind: basetypes.EdgeTests, SourceFile: "test_b.go", Line: 1},
	} {
		if err := graph.AddEdgeContext(ctx, edge); err != nil {
			t.Fatal(err)
		}
	}
	projector := newContextDerivedProjector(graph)
	projected, err := projector.OutgoingContext(ctx, "fn", Policy{})
	if err != nil {
		t.Fatal(err)
	}
	counts := make(map[basetypes.EdgeKind]int)
	for _, edge := range projected {
		counts[edge.Kind]++
	}
	for _, kind := range []basetypes.EdgeKind{
		basetypes.EdgeAccessesField,
		basetypes.EdgeCoveredBy,
	} {
		if counts[kind] != 1 {
			t.Fatalf("projection %s count = %d, edges = %#v", kind, counts[kind], projected)
		}
	}
}

// TestRouteProjectionDoesNotPersistReverseEdges verifies query projection leaves graph facts unchanged.
func TestRouteProjectionDoesNotPersistReverseEdges(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	graph.AddNodeContext(ctx, &basetypes.Node{ID: "route", Kind: basetypes.KindContract, Meta: map[string]any{basetypes.MetaContractType: "http"}})
	graph.AddNodeContext(ctx, &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction})
	graph.AddEdgeContext(ctx, &basetypes.Edge{From: "handler", To: "route", Kind: basetypes.EdgeProvides})
	_, err := mustQueryEngine(t, graph).QueryContext(ctx, QueryRequest{
		Starts: []string{"route"}, Targets: []string{"handler"}, Policy: Policy{Budget: Budget{MaxDepth: 1}, Profile: basetypes.FlowCall},
	})
	if err != nil {
		t.Fatal(err)
	}
	allEdges, err := graph.AllEdgesContext(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, edge := range allEdges {
		if edge.Kind == basetypes.EdgeRouteToHandler {
			t.Fatalf("query persisted route-handler edge: %#v", edge)
		}
	}
}
func TestQueryPolicyProjectsInterfaceDispatchAndFiltersSpeculative(t *testing.T) {
	graph := graph_memory.New()
	ifaceType := &basetypes.Node{ID: "iface-type", Kind: basetypes.KindType, Name: "Iface"}
	implType := &basetypes.Node{ID: "impl-type", Kind: basetypes.KindType, Name: "Impl"}
	ifaceMethod := &basetypes.Node{ID: "iface-method", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Iface"}
	implMethod := &basetypes.Node{ID: "impl-method", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Impl"}
	for _, node := range []*basetypes.Node{ifaceType, implType, ifaceMethod, implMethod} {
		graph.AddNodeContext(context.Background(), node)
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "impl-type", To: "iface-type", Kind: basetypes.EdgeImplements})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "impl-method", To: "impl-type", Kind: basetypes.EdgeMemberOf})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "iface-method", To: "iface-type", Kind: basetypes.EdgeMemberOf})
	engine := mustQueryEngine(t, graph)
	result, err := engine.QueryContext(context.Background(), QueryRequest{
		Starts: []string{"iface-method"}, Targets: []string{"impl-method"}, Direction: DirectionBidirectional,
		Policy: Policy{Budget: Budget{MaxDepth: 2}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeMethodDispatchTo}, IncludeMethodDispatch: true},
	})
	if err != nil || len(result.Paths) != 1 || result.Paths[0].Edges[0].Kind != basetypes.EdgeMethodDispatchTo {
		t.Fatalf("dispatch result = %+v, error = %v", result, err)
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "impl-method", To: "iface-method", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative})
	result, err = engine.QueryContext(context.Background(), QueryRequest{
		Starts: []string{"impl-method"}, Targets: []string{"iface-method"}, Direction: DirectionBidirectional,
		Policy: Policy{Budget: Budget{MaxDepth: 1}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, Confidence: ConfidenceFilter{Origins: []string{basetypes.OriginASTResolved}}},
	})
	if err != nil || len(result.Paths) != 0 {
		t.Fatalf("speculative-disabled result = %+v, error = %v", result, err)
	}
	result, err = engine.QueryContext(context.Background(), QueryRequest{
		Starts: []string{"impl-method"}, Targets: []string{"iface-method"}, Direction: DirectionBidirectional,
		Policy: Policy{Budget: Budget{MaxDepth: 1}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}},
	})
	if err != nil || len(result.Paths) != 1 {
		t.Fatalf("speculative-enabled result = %+v, error = %v", result, err)
	}
}
func TestCallFlowProfileEnablesDispatchProjection(t *testing.T) {
	graph := graph_memory.New()
	for _, node := range []*basetypes.Node{
		{ID: "iface-type", Kind: basetypes.KindType, Name: "Iface"},
		{ID: "impl-type", Kind: basetypes.KindType, Name: "Impl"},
		{ID: "iface-method", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Iface"},
		{ID: "impl-method", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Impl"},
	} {
		graph.AddNodeContext(context.Background(), node)
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "impl-type", To: "iface-type", Kind: basetypes.EdgeImplements})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "impl-method", To: "impl-type", Kind: basetypes.EdgeMemberOf})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "iface-method", To: "iface-type", Kind: basetypes.EdgeMemberOf})
	engine := mustQueryEngine(t, graph)
	result, err := engine.QueryContext(context.Background(), QueryRequest{
		Starts: []string{"iface-method"}, Targets: []string{"impl-method"},
		Policy: Policy{Budget: Budget{MaxDepth: 1}, Profile: basetypes.FlowCall},
	})
	if err != nil || len(result.Paths) != 1 || result.Paths[0].Edges[0].Kind != basetypes.EdgeMethodDispatchTo {
		t.Fatalf("call-flow result = %+v, error = %v", result, err)
	}
}
func TestDataFlowProfileNormalizesReadDirection(t *testing.T) {
	graph := graph_memory.New()
	for _, id := range []string{"reader", "value"} {
		graph.AddNodeContext(context.Background(), &basetypes.Node{ID: id, Kind: basetypes.KindVariable})
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "reader", To: "value", Kind: basetypes.EdgeReads})
	engine := mustQueryEngine(t, graph)
	result, err := engine.QueryContext(context.Background(), QueryRequest{
		Starts: []string{"value"}, Targets: []string{"reader"}, Direction: DirectionForward,
		Policy: Policy{Budget: Budget{MaxDepth: 1}, Profile: basetypes.FlowData},
	})
	if err != nil || len(result.Paths) != 1 {
		t.Fatalf("normalized read result = %+v, error = %v", result, err)
	}
	edge := result.Paths[0].Edges[0]
	if edge.From != "value" || edge.To != "reader" || edge.Kind != basetypes.EdgeReads {
		t.Fatalf("normalized read edge = %+v", edge)
	}
}
func TestDerivedRelationProjector(t *testing.T) {
	graph := graph_memory.New()
	for _, node := range []*basetypes.Node{
		{ID: "fn", Kind: basetypes.KindFunction},
		{ID: "field", Kind: basetypes.KindField},
		{ID: "test", Kind: basetypes.KindFunction},
	} {
		graph.AddNodeContext(context.Background(), node)
	}
	for _, edge := range []*basetypes.Edge{
		{From: "fn", To: "field", Kind: basetypes.EdgeReads},
		{From: "test", To: "fn", Kind: basetypes.EdgeTests},
	} {
		graph.AddEdgeContext(context.Background(), edge)
	}
	engine := mustQueryEngine(t, graph)
	for _, test := range []struct {
		from string
		to   string
		kind basetypes.EdgeKind
	}{
		{"fn", "field", basetypes.EdgeAccessesField},
		{"fn", "test", basetypes.EdgeCoveredBy},
	} {
		result, err := engine.QueryContext(context.Background(), QueryRequest{
			Starts: []string{test.from}, Targets: []string{test.to},
			Policy: Policy{Budget: Budget{MaxDepth: 1}, AllowedKinds: []basetypes.EdgeKind{test.kind}},
		})
		if err != nil || len(result.Paths) != 1 || result.Paths[0].Edges[0].Kind != test.kind {
			t.Fatalf("projection %s result = %+v, error = %v", test.kind, result, err)
		}
	}
}
func TestDerivedRelationProjectionRequiresPreciseTargets(t *testing.T) {
	graph := graph_memory.New()
	for _, node := range []*basetypes.Node{
		{ID: "fn", Kind: basetypes.KindFunction},
		{ID: "value", Kind: basetypes.KindVariable},
	} {
		graph.AddNodeContext(context.Background(), node)
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "fn", To: "value", Kind: basetypes.EdgeReads})
	engine := mustQueryEngine(t, graph)
	for _, test := range []struct {
		to   string
		kind basetypes.EdgeKind
	}{
		{"value", basetypes.EdgeAccessesField},
	} {
		result, err := engine.QueryContext(context.Background(), QueryRequest{
			Starts: []string{"fn"}, Targets: []string{test.to},
			Policy: Policy{Budget: Budget{MaxDepth: 1}, AllowedKinds: []basetypes.EdgeKind{test.kind}},
		})
		if err != nil || len(result.Paths) != 0 {
			t.Fatalf("unexpected %s projection = %+v, error = %v", test.kind, result, err)
		}
	}
}
func TestEventAndContractProfilesNormalizeReverseFacts(t *testing.T) {
	graph := graph_memory.New()
	for _, id := range []string{"listener", "topic", "handler", "route"} {
		graph.AddNodeContext(context.Background(), &basetypes.Node{ID: id, Kind: basetypes.KindFunction})
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "listener", To: "topic", Kind: basetypes.EdgeListensOn})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "handler", To: "route", Kind: basetypes.EdgeProvides})
	engine := mustQueryEngine(t, graph)
	for _, test := range []struct {
		from    string
		to      string
		profile basetypes.FlowProfile
		kind    basetypes.EdgeKind
	}{
		{"topic", "listener", basetypes.FlowEvent, basetypes.EdgeListensOn},
		{"route", "handler", basetypes.FlowContract, basetypes.EdgeProvides},
	} {
		result, err := engine.QueryContext(context.Background(), QueryRequest{
			Starts: []string{test.from}, Targets: []string{test.to},
			Policy: Policy{Budget: Budget{MaxDepth: 1}, Profile: test.profile},
		})
		if err != nil || len(result.Paths) != 1 || result.Paths[0].Edges[0].Kind != test.kind {
			t.Fatalf("profile %s result = %+v, error = %v", test.profile, result, err)
		}
	}
}

func TestEventProfileProjectsTopicContractsWithoutHTTPLeakage(t *testing.T) {
	graph := graph_memory.New()
	for _, node := range []*basetypes.Node{
		{ID: "publisher", Kind: basetypes.KindFunction},
		{ID: "provider-contract", Kind: basetypes.KindContract},
		{ID: "consumer-contract", Kind: basetypes.KindContract},
		{ID: "subscriber", Kind: basetypes.KindFunction},
		{ID: "http-contract", Kind: basetypes.KindContract},
	} {
		graph.AddNodeContext(context.Background(), node)
	}
	topicMeta := map[string]any{basetypes.MetaType: basetypes.ContractTopic}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "publisher", To: "provider-contract", Kind: basetypes.EdgeProvides, Meta: topicMeta})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "consumer-contract", To: "provider-contract", Kind: basetypes.EdgeMatches, Meta: topicMeta})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "subscriber", To: "consumer-contract", Kind: basetypes.EdgeConsumes, Meta: topicMeta})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "publisher", To: "http-contract", Kind: basetypes.EdgeProvides, Meta: map[string]any{basetypes.MetaType: basetypes.ContractHTTP}})

	engine := mustQueryEngine(t, graph)
	result, err := engine.QueryContext(context.Background(), QueryRequest{
		Starts: []string{"publisher"}, Targets: []string{"subscriber"},
		Policy: Policy{Budget: Budget{MaxDepth: 3}, Profile: basetypes.FlowEvent},
	})
	if err != nil || len(result.Paths) != 1 {
		t.Fatalf("topic event projection = %+v, error = %v", result, err)
	}
	for _, edge := range result.Paths[0].Edges {
		if edge.To == "http-contract" || edge.From == "http-contract" {
			t.Fatalf("HTTP contract leaked into event projection: %+v", edge)
		}
	}
}
func TestMethodDispatchIndexBindsProjectionRevision(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "method", Kind: basetypes.KindMethod})
	want, err := graph.ProjectionRevisionContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	projector, err := newContextMethodDispatchProjector(context.Background(), graph)
	if err != nil {
		t.Fatal(err)
	}
	if projector.Revision() != want {
		t.Fatalf("revision = %d, want %d", projector.Revision(), want)
	}
	if !projector.AnalysisRevision().Equal(analysiscontract.Current(want)) {
		t.Fatalf("analysis revision = %#v, want current contract at projection %d", projector.AnalysisRevision(), want)
	}
}
func TestDispatchProjectionLeavesFanoutToTraversal(t *testing.T) {
	projector := &MethodDispatchProjector{forward: map[string][]string{"iface": {"impl-a", "impl-b"}}}
	edges, err := projector.OutgoingContext(context.Background(), "iface", Policy{Budget: Budget{MaxFanout: 1}, IncludeMethodDispatch: true})
	if err != nil || len(edges) != 2 {
		t.Fatalf("edges = %+v, error = %v", edges, err)
	}
}
