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
