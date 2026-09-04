package graphquery

import (
	"context"
	"errors"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestChainQueryServiceQueryChains verifies ordinary path hydration through the unified service.
func TestChainQueryServiceQueryChains(t *testing.T) {
	graph := newQueryGraph()
	addQueryNode(graph, &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "Source"})
	addQueryNode(graph, &basetypes.Node{ID: "sink", Kind: basetypes.KindFunction, Name: "Sink"})
	addQueryEdge(graph, "source", "sink", basetypes.EdgeCalls)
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
	service := mustChainQueryService(t, newQueryGraph(), nil)
	_, err := service.QueryChains(ctx, QueryRequest{}, HydrateOptions{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("QueryChains(cancelled) error = %v", err)
	}
}
func TestChainQueryServicePropagatesQueryErrors(t *testing.T) {
	sentinel := errors.New("reader failed")
	reader := &failingEdgeReader{
		contextOnlyReader: &contextOnlyReader{
			nodes: []*basetypes.Node{
				{ID: "source", Kind: basetypes.KindFunction},
				{ID: "sink", Kind: basetypes.KindFunction},
			},
		},
		err: sentinel,
	}
	service, err := NewContextChainQueryService(context.Background(), reader, nil)
	if err != nil {
		t.Fatalf("NewContextChainQueryService() error = %v", err)
	}
	_, err = service.QueryChains(context.Background(), QueryRequest{
		Starts: []string{"source"}, Targets: []string{"sink"}, Direction: DirectionForward,
		Policy: Policy{Budget: Budget{MaxDepth: 1}},
	}, HydrateOptions{})
	if !errors.Is(err, sentinel) {
		t.Fatalf("QueryChains() error = %v, want %v", err, sentinel)
	}
}
