package seed

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
)

func newSeedService(t testing.TB, reader graph_store.ContextQueryReader) *Service {
	t.Helper()
	traversal, err := traverse.NewEngine(context.Background(), reader)
	if err != nil {
		t.Fatalf("traverse.NewEngine() error = %v", err)
	}
	return NewService(reader, traversal)
}
