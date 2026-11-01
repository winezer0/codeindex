package queryserv

import (
	"fmt"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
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

// BenchmarkQueryRoutesBackends measures query scaling on both production storage backends.
func BenchmarkQueryRoutesBackends(b *testing.B) {
	for _, backend := range []string{"memory", "sqlite"} {
		for _, count := range []int{100, 1000} {
			b.Run(fmt.Sprintf("%s/%d", backend, count), func(b *testing.B) {
				benchmarkRouteBackend(b, backend, count)
			})
		}
	}
}

// benchmarkRouteBackend separates fixture construction from measured route queries.
func benchmarkRouteBackend(b *testing.B, backend string, count int) {
	var store graph_store.Store = graph_memory.New()
	if backend == "sqlite" {
		db, err := graph_sqlite.Open(":memory:")
		if err != nil {
			b.Fatal(err)
		}
		b.Cleanup(func() {
			if err := db.Close(); err != nil {
				b.Error(err)
			}
		})
		store = db
		registerQuerySQLiteContract(b, db)
	}
	service := syntheticRouteServiceWithStore(b, count, store)
	paths := make([]string, count)
	for index := range paths {
		paths[index] = fmt.Sprintf("handlers/%04d.go", index)
	}
	request := toolscontract.RouteQueryRequest{Paths: paths, Languages: []string{"go"}, Limit: count}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, err := service.QueryRoutes(b.Context(), request); err != nil {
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

// syntheticRouteService creates the default in-memory query fixture.
func syntheticRouteService(tb testing.TB, count int) *Service {
	return syntheticRouteServiceWithStore(tb, count, graph_memory.New())
}

// syntheticRouteServiceWithStore shares fixture construction across storage benchmarks.
func syntheticRouteServiceWithStore(tb testing.TB, count int, graph graph_store.Store) *Service {
	tb.Helper()
	nodes := make([]*basetypes.Node, 0, count*2)
	edges := make([]*basetypes.Edge, 0, count)
	for index := range count {
		path := fmt.Sprintf("handlers/%04d.go", index)
		route := syntheticNode(basetypes.KindEvent, fmt.Sprintf("/route/%04d", index), path, index+1)
		handler := syntheticNode(basetypes.KindFunction, fmt.Sprintf("Handle%04d", index), path, index+2)
		nodes = append(nodes, route, handler)
		edges = append(edges, &basetypes.Edge{From: handler.ID, To: route.ID, Kind: basetypes.EdgeProvides, SourceFile: path, Line: index + 1, Origin: basetypes.OriginASTResolved})
	}
	applyQuerySQLiteScope(tb, nodes, edges)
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
