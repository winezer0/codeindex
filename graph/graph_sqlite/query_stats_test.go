package graph_sqlite

import (
	"context"
	"fmt"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// BenchmarkStatsQueryContext measures aggregate statistics without materializing nodes.
func BenchmarkStatsQueryContext(b *testing.B) {
	store, err := Open(":memory:")
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()
	for i := 0; i < 128; i++ {
		if err := store.AddNodeContext(context.Background(), &basetypes.Node{
			ID: fmt.Sprintf("node-%d", i), Kind: basetypes.KindFunction, Name: "run", Language: "go",
		}); err != nil {
			b.Fatal(err)
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := store.StatsQueryContext(context.Background(), graph_store.NodeQuery{}); err != nil {
			b.Fatal(err)
		}
	}
}
