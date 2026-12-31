package graphhttp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
)

func TestFactScopeFiltersBaseAndEnrichedEdges(t *testing.T) {
	edges := []*graphview.Relation{
		{From: "base", To: "sink", Kind: "value_flow"},
		{From: "enriched", To: "sink", Kind: "value_flow", FactOrigin: "enriched_facts", AnalysisRevision: "r1"},
	}
	if got := filterFactScope(edges, factScopeBase); len(got) != 1 || got[0].From != "base" {
		t.Fatalf("base facts = %#v", got)
	}
	if got := filterFactScope(edges, factScopeEnriched); len(got) != 1 || got[0].From != "enriched" {
		t.Fatalf("enriched facts = %#v", got)
	}
	if got := filterFactScope(edges, factScopeCombined); len(got) != 2 {
		t.Fatalf("combined facts = %#v", got)
	}
}

type pagedGraphProvider struct {
	httpfixture.RouteProvider
	nodes []*graphview.Node
	edges []*graphview.Relation
}

// WithContextReadSession serves pagination fixtures through the public query owner.
func (p *pagedGraphProvider) WithContextReadSession(ctx context.Context, fn func(graph_store.ContextReader) error) error {
	graph, err := httpfixture.NativeRouteGraph(ctx, p.nodes, p.edges)
	if err != nil {
		return err
	}
	for _, edge := range p.edges {
		node, err := graph.GetNodeContext(ctx, edge.From)
		if err != nil {
			return err
		}
		if node != nil {
			continue
		}
		if err := graph.AddNodeContext(ctx, &basetypes.Node{ID: edge.From, Kind: basetypes.KindFunction}); err != nil {
			return err
		}
	}
	return fn(graph)
}

func TestNodeInfoTextPaginationReportsFilteredTotal(t *testing.T) {
	provider := &pagedGraphProvider{nodes: []*graphview.Node{
		{ID: "needle-1", Kind: "function"}, {ID: "needle-2", Kind: "function"}, {ID: "other", Kind: "function"},
	}}
	response := httpfixture.Serve(testHandler(t, provider), http.MethodGet, "/api/codegraph/nodes?q=needle&page=1&pageSize=1", "")
	if response.Code != http.StatusOK {
		t.Fatalf("node info response = %d %s", response.Code, response.Body.String())
	}
	var body graphInfoPage[*graphview.Node]
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Total != 2 || body.TotalPages != 2 || len(body.Items) != 1 {
		t.Fatalf("node info pagination = %+v", body)
	}
}

func TestNativeUnresolvedEndpointPresentation(t *testing.T) {
	graph := graph_memory.New()
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "caller"}
	target := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Render", QualName: "views.Render", PkgName: "views", Language: basetypes.LanguageGo}
	target.ID = target.NativeNodeID()
	edge := &basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls}
	edge.SetTarget(target)
	if err := graph.AddBatchContext(t.Context(), []*basetypes.Node{caller}, []*basetypes.Edge{edge}); err != nil {
		t.Fatal(err)
	}
	handler := webCatalogHandler(t, graph)
	response := httpfixture.Serve(handler, http.MethodGet, "/api/codegraph/unrs?q=render", "")
	var nodes graphInfoPage[*graphview.Node]
	if err := json.Unmarshal(response.Body.Bytes(), &nodes); err != nil || response.Code != http.StatusOK ||
		nodes.Total != 1 || len(nodes.Items) != 1 || nodes.Items[0].ID != target.ID || nodes.Items[0].QualName != "views.Render" || !nodes.Items[0].ViewOnly {
		t.Fatalf("native unresolved nodes = %+v, status %d, err %v", nodes, response.Code, err)
	}
	response = httpfixture.Serve(handler, http.MethodGet, "/api/codegraph/edges?include_unrs=false", "")
	var edges graphInfoPage[graphview.NativeEdge]
	if err := json.Unmarshal(response.Body.Bytes(), &edges); err != nil || response.Code != http.StatusOK || edges.Total != 0 {
		t.Fatalf("excluded native edges = %+v, status %d, err %v", edges, response.Code, err)
	}
}

func TestUNRSPaginationReadsBeyondFirstEdgeBatch(t *testing.T) {
	edges := make([]*graphview.Relation, 1001)
	for index := range edges {
		edges[index] = &graphview.Relation{
			From: fmt.Sprintf("from-%d", index), To: (basetypes.ToNode{NodeKind: basetypes.KindModule, Name: fmt.Sprintf("missing-%d", index), Language: basetypes.LanguageGo}).InitToNodeID(), Kind: string(basetypes.EdgeDependsOnModule),
		}
	}
	provider := &pagedGraphProvider{edges: edges}
	request := httptest.NewRequest(http.MethodGet, "/api/codegraph/unrs?mode=edges&page=2&pageSize=1", nil)
	response := httpfixture.Serve(testHandler(t, provider), request.Method, request.URL.String(), "")
	if response.Code != http.StatusOK {
		t.Fatalf("UNRS edge response = %d %s", response.Code, response.Body.String())
	}
	var body graphInfoPage[*graphview.Edge]
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Total != 1001 || body.TotalPages != 1001 || len(body.Items) != 1 || body.Items[0].From != "from-1" {
		t.Fatalf("UNRS edge pagination = %+v", body)
	}
}

func TestEdgeInfoPaginationReadsBeyondFirstEdgeBatch(t *testing.T) {
	edges := make([]*graphview.Relation, 1001)
	for index := range edges {
		edges[index] = &graphview.Relation{From: fmt.Sprintf("from-%d", index), To: fmt.Sprintf("to-%d", index), Kind: string(basetypes.EdgeCalls)}
	}
	provider := &pagedGraphProvider{edges: edges}
	response := httpfixture.Serve(testHandler(t, provider), http.MethodGet, "/api/codegraph/edges?page=2&pageSize=1", "")
	if response.Code != http.StatusOK {
		t.Fatalf("edge info response = %d %s", response.Code, response.Body.String())
	}
	var body graphInfoPage[*graphview.Edge]
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Total != 1001 || body.TotalPages != 1001 || len(body.Items) != 1 || body.Items[0].From != "from-1" {
		t.Fatalf("edge info pagination = %+v", body)
	}
}

func TestUNRSNodePaginationReadsBeyondFirstEdgeBatch(t *testing.T) {
	edges := make([]*graphview.Relation, 1001)
	for index := range edges {
		edges[index] = &graphview.Relation{
			From: fmt.Sprintf("from-%d", index), To: (basetypes.ToNode{NodeKind: basetypes.KindModule, Name: fmt.Sprintf("missing-%d", index), Language: basetypes.LanguageGo}).InitToNodeID(), Kind: string(basetypes.EdgeDependsOnModule),
		}
	}
	provider := &pagedGraphProvider{edges: edges}
	request := httptest.NewRequest(http.MethodGet, "/api/codegraph/unrs?mode=nodes&page=2&pageSize=1", nil)
	response := httpfixture.Serve(testHandler(t, provider), request.Method, request.URL.String(), "")
	if response.Code != http.StatusOK {
		t.Fatalf("UNRS node response = %d %s", response.Code, response.Body.String())
	}
	var body graphInfoPage[*graphview.Node]
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Total != 1001 || body.TotalPages != 1001 || len(body.Items) != 1 || body.Items[0].ID == "" {
		t.Fatalf("UNRS node pagination = %+v", body)
	}
}

func TestFlowKindSetUsesSharedProfiles(t *testing.T) {
	callKinds := basetypes.FlowKindSet(basetypes.FlowCall)
	for _, kind := range []basetypes.EdgeKind{
		basetypes.EdgeCalls, basetypes.EdgeMethodDispatchTo, basetypes.EdgeRouteToHandler,
	} {
		if _, exists := callKinds[string(kind)]; !exists {
			t.Fatalf("control flow category missing %q", kind)
		}
	}
	if _, exists := callKinds[string(basetypes.EdgeProvides)]; exists {
		t.Fatal("provides must not be included in ordinary control flow")
	}
	for _, kind := range []basetypes.EdgeKind{basetypes.EdgeExtends, basetypes.EdgeImplements} {
		if _, exists := callKinds[string(kind)]; exists {
			t.Fatalf("structural edge %q must not be included in ordinary control flow", kind)
		}
	}

	dataKinds := basetypes.FlowKindSet(basetypes.FlowData)
	for _, kind := range basetypes.FlowKinds(basetypes.FlowData) {
		if _, exists := dataKinds[string(kind)]; !exists {
			t.Fatalf("data flow category missing %q", kind)
		}
	}

}

func TestFlowKindGroupsReturnOnlyControlflowAndDataflow(t *testing.T) {
	available := map[string]bool{
		string(basetypes.EdgeCalls):    true,
		string(basetypes.EdgeArgOf):    true,
		string(basetypes.EdgeProvides): true,
	}
	groups := basetypes.FlowKindGroups(available)
	if _, exists := groups["other"]; exists {
		t.Fatal("other flow kinds must be derived by the frontend")
	}
	callKinds := basetypes.FlowKindSet(basetypes.FlowCall)
	dataKinds := basetypes.FlowKindSet(basetypes.FlowData)
	seen := make(map[string]string)
	for group, kinds := range groups {
		for _, kind := range kinds {
			if !available[kind] {
				t.Fatalf("group %q contains unavailable kind %q", group, kind)
			}
			if previous, exists := seen[kind]; exists {
				t.Fatalf("kind %q appears in both %q and %q", kind, previous, group)
			}
			seen[kind] = group
		}
	}
	for kind := range available {
		expected := "other"
		if _, exists := callKinds[kind]; exists {
			expected = basetypes.FlowControlFlow
		} else if _, exists := dataKinds[kind]; exists {
			expected = basetypes.FlowDataFlow
		}
		if expected == "other" {
			if _, exists := seen[kind]; exists {
				t.Fatalf("other kind %q must not be returned by the backend", kind)
			}
			continue
		}
		if seen[kind] != expected {
			t.Fatalf("kind %q belongs to %q, got %q", kind, expected, seen[kind])
		}
	}
}
