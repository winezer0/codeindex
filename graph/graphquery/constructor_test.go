package graphquery

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
)

func mustQueryEngine(t *testing.T, reader graph_store.ContextQueryReader) *QueryEngine {
	t.Helper()
	engine, err := NewContextQueryEngineWithContext(context.Background(), reader)
	if err != nil {
		t.Fatalf("NewContextQueryEngineWithContext() error = %v", err)
	}
	return engine
}

func mustQueryContext(t *testing.T, engine *QueryEngine, ctx context.Context, request QueryRequest) QueryResult {
	t.Helper()
	result, err := engine.QueryContext(ctx, request)
	if err != nil {
		t.Fatalf("QueryContext() error = %v", err)
	}
	return result
}

func mustDispatchProjector(t *testing.T, reader graph_store.ContextProjectionReader) *DispatchProjector {
	t.Helper()
	projector, err := NewContextDispatchProjector(context.Background(), reader)
	if err != nil {
		t.Fatalf("NewContextDispatchProjector() error = %v", err)
	}
	return projector
}

func mustChainQueryService(t *testing.T, reader graph_store.ContextQueryReader, source SourceProvider, options ...HydrateOptions) *ChainQueryService {
	t.Helper()
	service, err := NewContextChainQueryService(context.Background(), reader, source, options...)
	if err != nil {
		t.Fatalf("NewContextChainQueryService() error = %v", err)
	}
	return service
}
