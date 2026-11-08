package routequery

import (
	"context"
	"testing"

	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type flowStub struct {
	request toolscontract.FlowPathRequest
	result  toolscontract.FlowPathResult
}

type routeStub struct{}

func (routeStub) QueryRoutes(context.Context, toolscontract.RouteQueryRequest) (toolscontract.RouteQueryResult, error) {
	return toolscontract.RouteQueryResult{Routes: []toolscontract.RouteInfo{{Route: toolscontract.NodeInfo{ID: "route"}}}}, nil
}

func (s *flowStub) QueryFlowPaths(_ context.Context, req toolscontract.FlowPathRequest) (toolscontract.FlowPathResult, error) {
	s.request = req
	return s.result, nil
}

func TestQueryDiscoversRoutesWhenIDsAreOmitted(t *testing.T) {
	stub := &flowStub{}
	service, err := New(stub, routeStub{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Query(t.Context(), toolscontract.RouteSinkRequest{SinkIDs: []string{"sink"}}); err != nil {
		t.Fatal(err)
	}
	if len(stub.request.SourceIDs) != 1 || stub.request.SourceIDs[0] != "route" {
		t.Fatalf("sources = %v, want discovered route", stub.request.SourceIDs)
	}
}

func TestQueryUsesFlowCallAndExtractsHandlerBinding(t *testing.T) {
	stub := &flowStub{result: toolscontract.FlowPathResult{
		FlowEvidence: toolscontract.FlowEvidence{Paths: []toolscontract.GraphPath{{
			NodeIDs: []string{"route", "handler", "sink"},
			Edges:   []toolscontract.EdgeInfo{{From: "route", To: "handler", Kind: basetypes.EdgeRouteToHandler}, {From: "handler", To: "sink", Kind: basetypes.EdgeCalls}},
		}},
		},
	}}
	service, err := New(stub, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Query(t.Context(), toolscontract.RouteSinkRequest{RouteIDs: []string{"route"}, SinkIDs: []string{"sink"}})
	if err != nil {
		t.Fatal(err)
	}
	if stub.request.Profile != basetypes.FlowCall {
		t.Fatalf("profile = %q, want FlowCall", stub.request.Profile)
	}
	if len(result.Bindings) != 1 || result.Bindings[0].HandlerID != "handler" {
		t.Fatalf("bindings = %+v", result.Bindings)
	}
}
