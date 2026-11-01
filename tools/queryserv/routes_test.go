package queryserv

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestQueryRoutesReturnsVersionedBindingsAndGaps verifies the bounded route snapshot contract.
func TestQueryRoutesReturnsVersionedBindingsAndGaps(t *testing.T) {
	t.Parallel()
	graph := graph_memory.New()
	routeA := &basetypes.Node{ID: "route-a", Kind: basetypes.KindEvent, Name: "/a/{id}", FilePath: "routes.go", StartLine: 2, Language: "go", Meta: map[string]any{basetypes.MetaEventKind: basetypes.EventKindRoute, basetypes.MetaHTTPMethod: "get", basetypes.MetaPath: "/a/{id}", basetypes.MetaPathParams: []string{"id"}, basetypes.MetaRouteMiddlewares: []string{"auth"}, basetypes.MetaRouterDiagnostics: []string{basetypes.RouterDiagnosticAmbiguousHandler}, basetypes.MetaRouterCandidateIDs: []string{"handler", "alternate"}}}
	routeB := &basetypes.Node{ID: "route-b", Kind: basetypes.KindEvent, Name: "/b", FilePath: "routes.go", StartLine: 3, Language: "go", Meta: map[string]any{basetypes.MetaEventKind: basetypes.EventKindRoute}}
	handler := &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "Handle", FilePath: "handler.go", StartLine: 8, Language: "go"}
	middleware := &basetypes.Node{ID: "auth", Kind: basetypes.KindFunction, Name: "Auth", FilePath: "handler.go", StartLine: 4, Language: "go"}
	alternate := &basetypes.Node{ID: "alternate", Kind: basetypes.KindFunction, Name: "Alternate", FilePath: "handler.go", StartLine: 10, Language: "go"}
	if err := graph.AddBatchContext(t.Context(), []*basetypes.Node{routeB, handler, routeA, middleware, alternate}, []*basetypes.Edge{{From: handler.ID, To: routeA.ID, Kind: basetypes.EdgeProvides, SourceFile: "routes.go", Line: 2, Origin: basetypes.OriginASTResolved}}); err != nil {
		t.Fatalf("AddBatchContext() error = %v", err)
	}
	service, err := NewService(graph)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	result, err := service.QueryRoutes(context.Background(), toolscontract.RouteQueryRequest{Paths: []string{"routes.go", "handler.go"}, Languages: []string{"go"}, Limit: 10})
	if err != nil {
		t.Fatalf("QueryRoutes() error = %v", err)
	}
	if result.GraphVersion == "" || result.AnalysisContract == "" || result.QueryContractVersion == "" {
		t.Fatalf("version identity missing = %#v", result)
	}
	projection := struct {
		Routes       []toolscontract.RouteInfo
		Capabilities []toolscontract.RouteCapabilityInfo
		Gaps         []toolscontract.RouteGapInfo
	}{result.Routes, result.Capabilities, result.Gaps}
	got, err := json.Marshal(projection)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	want := `{"Routes":[{"route":{"id":"route-a","kind":"event","name":"/a/{id}","file_path":"routes.go","start_line":2,"language":"go"},"methods":["GET"],"path":"/a/{p1}","parameters":["id"],"parameter_bindings":[{"name":"id","location":"path","anchor":{"id":"route-a","kind":"event","name":"/a/{id}","file_path":"routes.go","start_line":2,"language":"go"}}],"middleware":[{"id":"auth","kind":"function","name":"Auth","file_path":"handler.go","start_line":4,"language":"go"}],"participant_state":"unknown","handlers":[{"id":"handler","kind":"function","name":"Handle","file_path":"handler.go","start_line":8,"language":"go"}],"relations":[{"from":"handler","to":"route-a","kind":"provides","source_file":"routes.go","line":2,"origin":"ast_resolved","confidence":0.9,"confidence_source":"origin_policy","resolution_state":"resolved"}]},{"route":{"id":"route-b","kind":"event","name":"/b","file_path":"routes.go","start_line":3,"language":"go"},"path":"/b","participant_state":"unknown"}],"Capabilities":[{"language":"go","status":"partial","route_count":2,"gap_count":1}],"Gaps":[{"route_id":"route-b","file_path":"routes.go","line":3,"reason":"authoritative_handler_missing"}]}`
	if string(got) != want {
		t.Fatalf("QueryRoutes() projection = %s, want %s", got, want)
	}
	if len(result.Conflicts) != 1 || len(result.Conflicts[0].Candidates) != 2 || len(result.Diagnostics) != 1 {
		t.Fatalf("route issues = %#v / %#v", result.Conflicts, result.Diagnostics)
	}
}

// TestQueryRoutesRejectsUnboundedAndEscapingRequests verifies frozen path boundaries.
func TestQueryRoutesRejectsUnboundedAndEscapingRequests(t *testing.T) {
	t.Parallel()
	service, err := NewService(graph_memory.New())
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	tests := []struct {
		name  string
		paths []string
		want  string
	}{
		{name: "empty", want: "query routes: frozen paths are required"},
		{name: "escape", paths: []string{"../outside.go"}, want: "query routes: path must be repository-relative"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.QueryRoutes(t.Context(), toolscontract.RouteQueryRequest{Paths: test.paths})
			if err == nil || err.Error() != test.want {
				t.Fatalf("QueryRoutes() error = %v, want %q", err, test.want)
			}
		})
	}
	if _, err := service.QueryRoutes(t.Context(), toolscontract.RouteQueryRequest{Paths: []string{"a.go"}, Limit: maxRouteLimit + 1}); err == nil {
		t.Fatal("excessive route limit accepted")
	}
}
func TestRouteMetadataProjectionHandlesDecodedSlices(t *testing.T) {
	route := &basetypes.Node{ID: "route", Name: "/items", FilePath: "routes.go", Meta: map[string]any{
		basetypes.MetaPathParams: []any{"id", 7, " id "}, basetypes.MetaRouteMiddlewares: []any{"Auth", false},
	}}
	middleware := &basetypes.Node{ID: "auth", Name: "Auth", FilePath: "auth.go"}
	if got := routeParameters(route); len(got) != 1 || got[0] != "id" {
		t.Fatalf("parameters = %v", got)
	}
	projected := routeMiddlewareNodes(route, []*basetypes.Node{middleware}, map[string]struct{}{"auth.go": {}}, toolscontract.ScopeFilter{})
	if len(projected) != 1 || projected[0].ID != "auth" {
		t.Fatalf("middleware = %#v", projected)
	}
	if routePath(nil) != "" || routeMetaStrings(nil, "missing") != nil {
		t.Fatal("nil route metadata was not empty")
	}
}

// TestQueryRoutesKeepsUnknownMethodProjection verifies one registration is not reported twice.
func TestQueryRoutesKeepsUnknownMethodProjection(t *testing.T) {
	graph := graph_memory.New()
	legacy := &basetypes.Node{ID: "legacy", Kind: basetypes.KindEvent, Name: "/items", FilePath: "routes.go", StartLine: 8, Language: "go", Meta: map[string]any{basetypes.MetaEventKind: basetypes.EventKindRoute}}
	route := &basetypes.Node{ID: "route", Kind: basetypes.KindEvent, Name: "http::GET::/items", FilePath: "routes.go", StartLine: 8, Language: "go", Meta: map[string]any{basetypes.MetaEventKind: basetypes.EventKindRoute, basetypes.MetaHTTPMethod: "GET", basetypes.MetaPath: "/items", basetypes.MetaContractID: "http::GET::/items"}}
	handler := &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "Handle", FilePath: "handler.go", StartLine: 12, Language: "go"}
	if err := graph.AddBatchContext(t.Context(), []*basetypes.Node{legacy, route, handler}, []*basetypes.Edge{{From: handler.ID, To: route.ID, Kind: basetypes.EdgeProvides, SourceFile: "routes.go", Line: 8, Origin: basetypes.OriginASTResolved}}); err != nil {
		t.Fatal(err)
	}
	service, err := NewService(graph)
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.QueryRoutes(t.Context(), toolscontract.RouteQueryRequest{Paths: []string{"routes.go", "handler.go"}, Languages: []string{"go"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Routes) != 2 || len(result.Gaps) != 1 || result.Capabilities[0].Status != "partial" {
		t.Fatalf("routes=%#v gaps=%#v capabilities=%#v", result.Routes, result.Gaps, result.Capabilities)
	}
}

// TestCanonicalRoutesKeepSeparateSites prevents query deduplication from hiding registrations.
func TestCanonicalRoutesKeepSeparateSites(t *testing.T) {
	first := &basetypes.Node{ID: "a", ScopeID: "scope", FilePath: "routes.go", StartLine: 8, Name: "/items", Meta: map[string]any{basetypes.MetaHTTPMethod: "GET"}}
	otherLine := *first
	otherLine.ID = "b"
	otherLine.StartLine = 9
	otherScope := *first
	otherScope.ID = "c"
	otherScope.ScopeID = "other"
	unlocated := *first
	unlocated.ID = "d"
	unlocated.StartLine = 0
	result := canonicalRouteNodes([]*basetypes.Node{first, &otherLine, &otherScope, &unlocated}, nil)
	if len(result) != 4 {
		t.Fatalf("distinct registrations were coalesced: %d", len(result))
	}
}
