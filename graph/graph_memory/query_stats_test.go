package graph_memory

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestStatsQueryContext checks exact induced counts, pagination independence, and empty categories.
func TestStatsQueryContext(t *testing.T) {
	graph := New()
	nodes := []*basetypes.Node{
		{ID: "a", Name: "a", Kind: basetypes.KindFunction, Language: "go", PkgName: "pkg"},
		{ID: "b", Name: "b", Kind: basetypes.KindFunction, Language: "go", PkgName: "pkg"},
		{ID: "c", Name: "c", Kind: basetypes.KindFile, FilePath: "other.go"},
	}
	for _, node := range nodes {
		if err := graph.AddNodeContext(t.Context(), node); err != nil {
			t.Fatal(err)
		}
	}
	for _, pair := range [][2]string{{"a", "b"}, {"b", "c"}} {
		if err := graph.AddEdgeContext(t.Context(), &basetypes.Edge{From: pair[0], To: pair[1], Kind: basetypes.EdgeCalls}); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		name  string
		query graph_store.NodeQuery
		want  graph_store.GraphStats
	}{
		{name: "all", want: graph_store.GraphStats{TotalNodes: 3, TotalEdges: 2, ByKind: map[string]int{string(basetypes.KindFunction): 2, string(basetypes.KindFile): 1}, ByLanguage: map[string]int{"go": 2, "": 1}}},
		{name: "filtered without pagination", query: graph_store.NodeQuery{Packages: []string{"pkg"}, Limit: 1, Offset: 10}, want: graph_store.GraphStats{TotalNodes: 2, TotalEdges: 1, ByKind: map[string]int{string(basetypes.KindFunction): 2}, ByLanguage: map[string]int{"go": 2}}},
		{name: "empty", query: graph_store.NodeQuery{Languages: []string{"java"}}, want: graph_store.GraphStats{ByKind: map[string]int{}, ByLanguage: map[string]int{}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := graph.StatsQueryContext(t.Context(), test.query)
			if err != nil || !reflect.DeepEqual(got, test.want) {
				t.Fatalf("statistics=%+v want=%+v error=%v", got, test.want, err)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := graph.StatsQueryContext(ctx, graph_store.NodeQuery{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled stats=%v", err)
	}
	if _, err := countStatisticsEdges(ctx, []*basetypes.Edge{{To: "a"}}, map[string]struct{}{"a": {}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled edge count=%v", err)
	}
}
