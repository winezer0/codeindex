package contracts

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/parser/basetypes"
)

// BenchmarkStorageRouteCoalescing measures a duplicate-heavy SQLite rewrite including its commit.
func BenchmarkStorageRouteCoalescing(b *testing.B) {
	b.ReportAllocs()
	for iteration := 0; iteration < b.N; iteration++ {
		b.StopTimer()
		s, err := graph_sqlite.Open(filepath.Join(b.TempDir(), "routes.sqlite"))
		if err != nil {
			b.Fatal(err)
		}
		nodes := make([]*basetypes.Node, 0, 400)
		for line := 1; line <= 200; line++ {
			for _, projection := range []string{"event", "contract"} {
				nodes = append(nodes, &basetypes.Node{ID: fmt.Sprintf("%s-%d", projection, line), Kind: basetypes.KindEvent, Name: "/items", FilePath: "routes.go", StartLine: line, StartCol: 1, Meta: map[string]any{basetypes.MetaEventKind: basetypes.EventKindRoute, basetypes.MetaHTTPMethod: "GET", basetypes.MetaPath: "/items"}})
			}
		}
		if err = s.AddBatchContext(b.Context(), nodes, nil); err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
		err = CanonicalizeRoutes(b.Context(), s)
		b.StopTimer()
		if err != nil {
			b.Fatal(err)
		}
		got, err := s.AllNodesContext(b.Context())
		if err != nil || len(got) != 200 {
			b.Fatalf("canonical routes: count=%d err=%v", len(got), err)
		}
		if err = s.Close(); err != nil {
			b.Fatal(err)
		}
	}
}
