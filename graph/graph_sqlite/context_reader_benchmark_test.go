package graph_sqlite

import (
	"context"
	"fmt"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func BenchmarkContextQueryReaderAllNodes(b *testing.B) {
	store, err := Open(":memory:")
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()
	for i := 0; i < 128; i++ {
		store.AddNodeContext(context.Background(), &basetypes.Node{ID: fmt.Sprintf("node-%d", i), Kind: basetypes.KindFunction, Name: "run"})
	}
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := store.AllNodesContext(ctx); err != nil {
			b.Fatal(err)
		}
	}
}
