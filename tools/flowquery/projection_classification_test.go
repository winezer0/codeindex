package flowquery

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graphquery"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func TestClassifyFlowPathUsesCurrentPairBindings(t *testing.T) {
	bound := graphquery.Path{
		Nodes: []string{"source-a", "value", "sink-a"},
		Edges: []*basetypes.Edge{
			{From: "source-a", To: "value", Kind: basetypes.EdgeReturnsTo, SourceFile: "main.go", Line: 1, Meta: map[string]any{basetypes.MetaReturnPosition: 0}},
			{From: "value", To: "sink-a", Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 2, Meta: map[string]any{basetypes.MetaArgIndex: 3}},
		},
	}
	unboundPair := graphquery.Path{Nodes: []string{"source-b", "sink-b"}, Edges: []*basetypes.Edge{{From: "source-b", To: "sink-b", Kind: basetypes.EdgeArgOf}}}
	request := toolscontract.FlowPathRequest{
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint,
			SourceReturnIndexes: map[string][]int{"source-a": {0}},
			TargetArgIndexes:    map[string][]int{"sink-a": {3}},
		},
	}
	if got := classifyFlowPath(request, bound); got != toolscontract.FlowPathVerified {
		t.Fatalf("bound path classification=%q", got)
	}
	if got := classifyFlowPath(request, unboundPair); got != toolscontract.FlowPathCandidate {
		t.Fatalf("unbound pair classification=%q", got)
	}
}

func TestClassifyUnboundTaintSeparatesCandidateAndExecutionOnly(t *testing.T) {
	request := toolscontract.FlowPathRequest{
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint},
	}
	candidate := graphquery.Path{Nodes: []string{"source", "sink"}, Edges: []*basetypes.Edge{{From: "source", To: "sink", Kind: basetypes.EdgeArgOf}}}
	execution := graphquery.Path{Nodes: []string{"source", "sink"}, Edges: []*basetypes.Edge{{From: "source", To: "sink", Kind: basetypes.EdgeCalls}}}
	if got := classifyFlowPath(request, candidate); got != toolscontract.FlowPathCandidate {
		t.Fatalf("carrier path classification=%q", got)
	}
	if got := classifyFlowPath(request, execution); got != toolscontract.FlowPathExecutionOnly {
		t.Fatalf("execution path classification=%q", got)
	}
}

func TestClassifyCandidateScopedOverlayCannotBeVerified(t *testing.T) {
	request := toolscontract.FlowPathRequest{
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint,
			SourceReturnIndexes: map[string][]int{"source": {0}},
			TargetArgIndexes:    map[string][]int{"sink": {3}},
		},
	}
	path := graphquery.Path{Nodes: []string{"source", "sink"}, Edges: []*basetypes.Edge{
		{From: "source", To: "sink", Kind: basetypes.EdgeArgOf, Meta: map[string]any{basetypes.MetaCandidate: true, basetypes.MetaArgIndex: 3, basetypes.MetaCallSiteID: "call-1"}},
	}}
	if got := classifyFlowPath(request, path); got != toolscontract.FlowPathCandidate {
		t.Fatalf("candidate-scoped overlay classification=%q", got)
	}
}

func TestClassifyRouteSourceWithRequestBinding(t *testing.T) {
	route := basetypes.ToNode{NodeKind: basetypes.KindContract, Name: "http::GET::/unsafe/dig", IsResolved: true}.ToNodeID()
	meta := basetypes.ApplyFrameworkBinding(map[string]any{basetypes.MetaDerivedFrom: basetypes.EdgeProvides}, basetypes.FrameworkBinding{
		Kind: basetypes.FrameworkBindingRoute, SourceContractID: route, RuntimeEntryID: "handler", TargetCallableID: "handler", Status: basetypes.FrameworkBindingAuthoritative,
	})
	path := graphquery.Path{
		Nodes: []string{route, "handler", "request-api", "host", "sink"},
		Edges: []*basetypes.Edge{
			{From: route, To: "handler", Kind: basetypes.EdgeRouteToHandler, Meta: meta},
			{From: "request-api", To: "host", Kind: basetypes.EdgeReturnsTo, Meta: map[string]any{
				basetypes.MetaSemanticCategory: "query_get", basetypes.MetaReturnPosition: 0, basetypes.MetaCallerCallable: "handler", basetypes.MetaCallSiteID: "get-query",
			}},
			{From: "host", To: "sink", Kind: basetypes.EdgeArgOf, Meta: map[string]any{basetypes.MetaArgIndex: 3, basetypes.MetaCallSiteID: "exec-command"}},
		},
	}
	request := toolscontract.FlowPathRequest{
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint,
			TargetArgIndexes: map[string][]int{"sink": {3}},
		},
	}
	if got := classifyFlowPath(request, path); got != toolscontract.FlowPathVerified {
		t.Fatalf("route-bound path classification=%q", got)
	}
}

func TestEdgeInfoPreservesCompleteFrameworkBinding(t *testing.T) {
	want := basetypes.FrameworkBinding{
		Kind: basetypes.FrameworkBindingRoute, RegistrationID: "routes.go:8:http::GET::/users",
		RuntimeEntryID: "handler", SourceContractID: "route", TargetCallableID: "handler",
		TargetValueID: "request", TargetSlot: 1, HasTargetSlot: true, DispatchID: "http::GET::/users",
		Status: basetypes.FrameworkBindingAuthoritative, Evidence: string(basetypes.EdgeProvides),
	}
	edge := &basetypes.Edge{From: "route", To: "handler", Kind: basetypes.EdgeRouteToHandler, Meta: basetypes.ApplyFrameworkBinding(nil, want)}
	got := edgeInfo(edge)
	if got.FrameworkBinding() != want {
		t.Fatalf("edge info binding = %+v", got)
	}
}

func TestClassifyCallableSourceWithOwnedRequestBindingIsVerified(t *testing.T) {
	path := graphquery.Path{Nodes: []string{"handler", "request-api", "host", "sink"}, Edges: []*basetypes.Edge{
		{From: "request-api", To: "host", Kind: basetypes.EdgeReturnsTo, Meta: map[string]any{
			basetypes.MetaSemanticCategory: "query_get", basetypes.MetaReturnPosition: 0, basetypes.MetaCallerCallable: "handler", basetypes.MetaCallSiteID: "get-query",
		}},
		{From: "host", To: "sink", Kind: basetypes.EdgeArgOf, Meta: map[string]any{basetypes.MetaArgIndex: 3, basetypes.MetaCallSiteID: "exec-command"}},
	}}
	request := toolscontract.FlowPathRequest{
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint,
			TargetArgIndexes: map[string][]int{"sink": {3}},
		},
	}
	if got := classifyFlowPath(request, path); got != toolscontract.FlowPathVerified {
		t.Fatalf("callable-owned request path classification=%q", got)
	}
}
