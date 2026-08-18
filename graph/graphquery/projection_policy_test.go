package graphquery

import (
	"context"
	"testing"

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
		Policy: Policy{MaxDepth: 3, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeRouteDispatches, basetypes.EdgeCalls}},
	})
	if err != nil || len(result.Paths) != 0 {
		t.Fatalf("route-disabled result = %+v, error = %v", result, err)
	}
	result, err = without.QueryContext(context.Background(), QueryRequest{
		Starts: []string{"route"}, Targets: []string{"sink"}, Direction: DirectionBidirectional,
		Policy: Policy{MaxDepth: 3, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeRouteDispatches, basetypes.EdgeCalls}, IncludeRoutes: true},
	})
	if err != nil || len(result.Paths) != 1 || result.Paths[0].Edges[0].Kind != basetypes.EdgeRouteDispatches {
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
			Policy: Policy{Profile: basetypes.FlowCall, MaxDepth: 1},
		})
		if err != nil || len(result.Paths) != 1 || result.Paths[0].Edges[0].Kind != basetypes.EdgeRouteDispatches {
			t.Fatalf("route kind %s result = %+v, error = %v", route.Kind, result, err)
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
		Policy: Policy{MaxDepth: 2, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeDispatchesTo}, IncludeDispatch: true},
	})
	if err != nil || len(result.Paths) != 1 || result.Paths[0].Edges[0].Kind != basetypes.EdgeDispatchesTo {
		t.Fatalf("dispatch result = %+v, error = %v", result, err)
	}

	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "impl-method", To: "iface-method", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative})
	result, err = engine.QueryContext(context.Background(), QueryRequest{
		Starts: []string{"impl-method"}, Targets: []string{"iface-method"}, Direction: DirectionBidirectional,
		Policy: Policy{MaxDepth: 1, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}},
	})
	if err != nil || len(result.Paths) != 0 {
		t.Fatalf("speculative-disabled result = %+v, error = %v", result, err)
	}
	result, err = engine.QueryContext(context.Background(), QueryRequest{
		Starts: []string{"impl-method"}, Targets: []string{"iface-method"}, Direction: DirectionBidirectional,
		Policy: Policy{MaxDepth: 1, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, IncludeSpeculative: true},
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
		Policy: Policy{Profile: basetypes.FlowCall, MaxDepth: 1},
	})
	if err != nil || len(result.Paths) != 1 || result.Paths[0].Edges[0].Kind != basetypes.EdgeDispatchesTo {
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
		Policy: Policy{Profile: basetypes.FlowData, MaxDepth: 1},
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
		{ID: "exec", Kind: basetypes.KindFunction, QualName: "os/exec.Command"},
		{ID: "test", Kind: basetypes.KindFunction},
	} {
		graph.AddNodeContext(context.Background(), node)
	}
	for _, edge := range []*basetypes.Edge{
		{From: "fn", To: "field", Kind: basetypes.EdgeReads},
		{From: "fn", To: "exec", Kind: basetypes.EdgeCalls},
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
		{"fn", "exec", basetypes.EdgeExecutesProcess},
		{"fn", "test", basetypes.EdgeCoveredBy},
	} {
		result, err := engine.QueryContext(context.Background(), QueryRequest{
			Starts: []string{test.from}, Targets: []string{test.to},
			Policy: Policy{AllowedKinds: []basetypes.EdgeKind{test.kind}, MaxDepth: 1},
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
		{ID: "similar-exec", Kind: basetypes.KindFunction, QualName: "example.execCommand"},
	} {
		graph.AddNodeContext(context.Background(), node)
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "fn", To: "value", Kind: basetypes.EdgeReads})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "fn", To: "similar-exec", Kind: basetypes.EdgeCalls})
	engine := mustQueryEngine(t, graph)
	for _, test := range []struct {
		to   string
		kind basetypes.EdgeKind
	}{
		{"value", basetypes.EdgeAccessesField},
		{"similar-exec", basetypes.EdgeExecutesProcess},
	} {
		result, err := engine.QueryContext(context.Background(), QueryRequest{
			Starts: []string{"fn"}, Targets: []string{test.to},
			Policy: Policy{AllowedKinds: []basetypes.EdgeKind{test.kind}, MaxDepth: 1},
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
			Policy: Policy{Profile: test.profile, MaxDepth: 1},
		})
		if err != nil || len(result.Paths) != 1 || result.Paths[0].Edges[0].Kind != test.kind {
			t.Fatalf("profile %s result = %+v, error = %v", test.profile, result, err)
		}
	}
}

func TestDispatchIndexBindsProjectionRevision(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "method", Kind: basetypes.KindMethod})
	want, err := graph.ProjectionRevisionContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	projector, err := NewContextDispatchProjector(context.Background(), graph)
	if err != nil {
		t.Fatal(err)
	}
	if projector.Revision() != want {
		t.Fatalf("revision = %d, want %d", projector.Revision(), want)
	}
}

func TestProjectionShadowComparisonReportsLegacyDifference(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "route", Kind: basetypes.KindContract, Meta: map[string]any{basetypes.MetaContractType: basetypes.ContractHTTP}})
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "handler", To: "route", Kind: basetypes.EdgeProvides})
	engine := mustQueryEngine(t, graph)
	result, err := engine.QueryContext(context.Background(), QueryRequest{
		Starts: []string{"route"}, Targets: []string{"handler"},
		Policy: Policy{Profile: basetypes.FlowCall, ShadowCompare: true, MaxDepth: 1},
	})
	if err != nil || len(result.Paths) != 1 {
		t.Fatalf("result = %+v, error = %v", result, err)
	}
	found := false
	for _, diagnostic := range result.Diagnostics {
		found = found || diagnostic.Code == "projection_shadow_mismatch"
	}
	if !found {
		t.Fatal("missing projection shadow mismatch diagnostic")
	}
}

func TestDispatchProjectionLeavesFanoutToTraversal(t *testing.T) {
	projector := &DispatchProjector{forward: map[string][]string{"iface": {"impl-a", "impl-b"}}}
	edges, err := projector.OutgoingContext(context.Background(), "iface", Policy{IncludeDispatch: true, MaxFanout: 1})
	if err != nil || len(edges) != 2 {
		t.Fatalf("edges = %+v, error = %v", edges, err)
	}
}
