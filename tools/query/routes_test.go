package query

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	toolscontract "github.com/winezer0/codeindex/tools/contract"
	"github.com/winezer0/parser/basetypes"
)

// TestQueryRoutesReturnsVersionedBindingsAndGaps verifies the bounded route snapshot contract.
func TestQueryRoutesReturnsVersionedBindingsAndGaps(t *testing.T) {
	t.Parallel()
	graph := graph_memory.New()
	routeA := &basetypes.Node{ID: "route-a", Kind: basetypes.KindEvent, Name: "/a/{id}", FilePath: "routes.go", StartLine: 2, Language: "go", Meta: map[string]any{basetypes.MetaEventKind: basetypes.EventKindRoute, basetypes.MetaHTTPMethod: "get", basetypes.MetaPath: "/a/{id}", basetypes.MetaPathParams: []string{"id"}}}
	routeB := &basetypes.Node{ID: "route-b", Kind: basetypes.KindEvent, Name: "/b", FilePath: "routes.go", StartLine: 3, Language: "go", Meta: map[string]any{basetypes.MetaEventKind: basetypes.EventKindRoute}}
	handler := &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "Handle", FilePath: "handler.go", StartLine: 8, Language: "go"}
	if err := graph.AddBatchContext(t.Context(), []*basetypes.Node{routeB, handler, routeA}, []*basetypes.Edge{{From: handler.ID, To: routeA.ID, Kind: basetypes.EdgeProvides, SourceFile: "routes.go", Line: 2, Origin: basetypes.OriginASTResolved}}); err != nil {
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
	want := `{"Routes":[{"route":{"id":"route-a","kind":"event","name":"/a/{id}","file_path":"routes.go","start_line":2,"language":"go"},"methods":["GET"],"path":"/a/{id}","parameters":["id"],"handlers":[{"id":"handler","kind":"function","name":"Handle","file_path":"handler.go","start_line":8,"language":"go"}],"relations":[{"from":"handler","to":"route-a","kind":"provides","source_file":"routes.go","line":2,"origin":"ast_resolved","confidence":0.9,"confidence_source":"origin_policy","resolution_state":"confirmed"}]},{"route":{"id":"route-b","kind":"event","name":"/b","file_path":"routes.go","start_line":3,"language":"go"},"path":"/b"}],"Capabilities":[{"language":"go","status":"partial","route_count":2,"gap_count":1}],"Gaps":[{"route_id":"route-b","file_path":"routes.go","line":3,"reason":"authoritative_handler_missing"}]}`
	if string(got) != want {
		t.Fatalf("QueryRoutes() projection = %s, want %s", got, want)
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
}
