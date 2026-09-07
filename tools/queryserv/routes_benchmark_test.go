package queryserv

import (
	"fmt"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

const syntheticRouteCount = 1000

// BenchmarkQueryRoutesSynthetic records a repeatable large route-query baseline.
func BenchmarkQueryRoutesSynthetic(b *testing.B) {
	service := syntheticRouteService(b, syntheticRouteCount)
	paths := make([]string, syntheticRouteCount)
	for index := range paths {
		paths[index] = fmt.Sprintf("handlers/%04d.go", index)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, err := service.QueryRoutes(b.Context(), toolscontract.RouteQueryRequest{Paths: paths, Languages: []string{"go"}, Limit: syntheticRouteCount}); err != nil {
			b.Fatal(err)
		}
	}
}

// TestQueryRoutesSyntheticLimitIsStable verifies large inputs stay bounded and deterministic.
func TestQueryRoutesSyntheticLimitIsStable(t *testing.T) {
	service := syntheticRouteService(t, 100)
	paths := make([]string, 100)
	for index := range paths {
		paths[index] = fmt.Sprintf("handlers/%04d.go", index)
	}
	request := toolscontract.RouteQueryRequest{Paths: paths, Languages: []string{"go"}, Limit: 10}
	first, err := service.QueryRoutes(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.QueryRoutes(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	if !first.Truncated || first.TruncationReason != "route_limit_reached" || len(first.Routes) != 10 || first.Routes[0].Route.ID != second.Routes[0].Route.ID || first.Routes[9].Route.ID != second.Routes[9].Route.ID {
		t.Fatalf("first = %#v, second = %#v", first, second)
	}
}
func syntheticRouteService(tb testing.TB, count int) *Service {
	tb.Helper()
	graph := graph_memory.New()
	nodes := make([]*basetypes.Node, 0, count*2)
	edges := make([]*basetypes.Edge, 0, count)
	for index := range count {
		path := fmt.Sprintf("handlers/%04d.go", index)
		route := syntheticNode(basetypes.KindEvent, fmt.Sprintf("/route/%04d", index), path, index+1)
		handler := syntheticNode(basetypes.KindFunction, fmt.Sprintf("Handle%04d", index), path, index+2)
		nodes = append(nodes, route, handler)
		edges = append(edges, &basetypes.Edge{From: handler.ID, To: route.ID, Kind: basetypes.EdgeProvides, SourceFile: path, Line: index + 1, Origin: basetypes.OriginASTResolved})
	}
	if err := graph.AddBatchContext(tb.Context(), nodes, edges); err != nil {
		tb.Fatal(err)
	}
	service, err := NewService(graph)
	if err != nil {
		tb.Fatal(err)
	}
	return service
}
func syntheticNode(kind basetypes.NodeKind, name, path string, line int) *basetypes.Node {
	id := basetypes.ToNode{NodeKind: kind, Name: name, FilePath: path, StartLine: line, Language: "go", IsResolved: true}.ToNodeID()
	meta := map[string]any(nil)
	if kind == basetypes.KindEvent {
		meta = map[string]any{basetypes.MetaEventKind: basetypes.EventKindRoute}
	}
	return &basetypes.Node{ID: id, Kind: kind, Name: name, FilePath: path, StartLine: line, Language: "go", Meta: meta}
}
