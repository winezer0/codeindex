package traverse

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func mustEngine(t *testing.T, reader graph_store.ContextQueryReader) *Engine {
	t.Helper()
	engine, err := NewEngine(context.Background(), reader)
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
	}
	return engine
}
func mustQueryContext(t *testing.T, engine *Engine, ctx context.Context, request QueryRequest) QueryResult {
	t.Helper()
	result, err := engine.QueryContext(ctx, request)
	if err != nil {
		t.Fatalf("QueryContext() error = %v", err)
	}
	return result
}
func mustMethodDispatchProjector(t *testing.T, reader graph_store.ContextProjectionReader) *MethodDispatchProjector {
	t.Helper()
	projector, err := newContextMethodDispatchProjector(context.Background(), reader)
	if err != nil {
		t.Fatalf("newContextMethodDispatchProjector() error = %v", err)
	}
	return projector
}

func edgeKinds(path Path) []basetypes.EdgeKind {
	kinds := make([]basetypes.EdgeKind, 0, len(path.Edges))
	for _, edge := range path.Edges {
		kinds = append(kinds, edge.Kind)
	}
	return kinds
}
