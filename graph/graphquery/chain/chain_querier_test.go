package chain

import (
	"context"
	"errors"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/parser/basetypes"
)

// TestChainQueryServiceQueryChains verifies ordinary path hydration through the unified service.
func TestChainQueryServiceQueryChains(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "Source"})
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "sink", Kind: basetypes.KindFunction, Name: "Sink"})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "source", To: "sink", Kind: basetypes.EdgeCalls})
	service := mustChainQueryService(t, graph, nil)
	chains, err := service.QueryChains(context.Background(), QueryRequest{
		Starts: []string{"source"}, Targets: []string{"sink"}, Direction: DirectionBidirectional,
		Policy: Policy{Budget: Budget{MaxDepth: 2}},
	}, HydrateOptions{})
	if err != nil {
		t.Fatalf("QueryChains() error = %v", err)
	}
	if len(chains) != 1 || len(chains[0].Path.Nodes) != 2 {
		t.Fatalf("QueryChains() = %#v", chains)
	}
}

// TestChainQueryServiceCancellation verifies cancellation is returned before graph work.
func TestChainQueryServiceCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	service := mustChainQueryService(t, graph_memory.New(), nil)
	_, err := service.QueryChains(ctx, QueryRequest{}, HydrateOptions{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("QueryChains(cancelled) error = %v", err)
	}
}
func TestChainQueryServicePropagatesQueryErrors(t *testing.T) {
	sentinel := errors.New("reader failed")
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "source", Kind: basetypes.KindFunction})
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "sink", Kind: basetypes.KindFunction})
	reader := &failingReader{ContextQueryReader: graph, err: sentinel}
	traversal, err := traverse.NewEngine(context.Background(), reader)
	if err != nil {
		t.Fatalf("traverse.NewEngine() error = %v", err)
	}
	service, err := NewService(context.Background(), reader, traversal, nil)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	_, err = service.QueryChains(context.Background(), QueryRequest{
		Starts: []string{"source"}, Targets: []string{"sink"}, Direction: DirectionForward,
		Policy: Policy{Budget: Budget{MaxDepth: 1}},
	}, HydrateOptions{})
	if !errors.Is(err, sentinel) {
		t.Fatalf("QueryChains() error = %v, want %v", err, sentinel)
	}
}

type failingReader struct {
	graph_store.ContextQueryReader
	err error
}

func (r *failingReader) GetOutEdgesContext(context.Context, string) ([]*basetypes.Edge, error) {
	return nil, r.err
}

func (r *failingReader) OutEdgesContextBatch(context.Context, []string) (map[string][]*basetypes.Edge, error) {
	return nil, r.err
}

func (r *failingReader) GetOutEdgesByNodeIDsContext(context.Context, []string) (map[string][]*basetypes.Edge, error) {
	return nil, r.err
}

func mustChainQueryService(t testing.TB, reader graph_store.ContextQueryReader, source SourceProvider) *Service {
	t.Helper()
	traversal, err := traverse.NewEngine(context.Background(), reader)
	if err != nil {
		t.Fatalf("traverse.NewEngine() error = %v", err)
	}
	service, err := NewService(context.Background(), reader, traversal, source)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	return service
}
