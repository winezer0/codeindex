package traverse

import (
	"context"
	"errors"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

func TestQueryContextPropagatesReaderCancellation(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "source", Kind: basetypes.KindFunction})
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "target", Kind: basetypes.KindFunction})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "source", To: "target", Kind: basetypes.EdgeCalls})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := newEngine(graph).QueryContext(ctx, QueryRequest{
		Starts: []string{"source"}, Targets: []string{"target"}, Direction: querypolicy.DirectionBidirectional,
		Policy: Policy{Budget: Budget{MaxDepth: 2, MaxPaths: 1}},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("QueryContext error = %v, want context.Canceled", err)
	}
}

func TestQueryContextEnforcesGraphScopeDuringTraversal(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	for _, node := range []*basetypes.Node{
		{ID: "source", Kind: basetypes.KindFunction, WorkspaceID: "allowed"},
		{ID: "foreign", Kind: basetypes.KindFunction, WorkspaceID: "foreign"},
		{ID: "target", Kind: basetypes.KindFunction, WorkspaceID: "allowed"},
	} {
		if err := graph.AddNodeContext(ctx, node); err != nil {
			t.Fatal(err)
		}
	}
	for _, edge := range []*basetypes.Edge{{From: "source", To: "foreign", Kind: basetypes.EdgeCalls}, {From: "foreign", To: "target", Kind: basetypes.EdgeCalls}} {
		if err := graph.AddEdgeContext(ctx, edge); err != nil {
			t.Fatal(err)
		}
	}
	result, err := newEngine(graph).QueryContext(ctx, QueryRequest{
		Starts: []string{"source"}, Targets: []string{"target"}, Direction: querypolicy.DirectionForward,
		Policy: Policy{Scope: querypolicy.GraphScope{WorkspaceID: "allowed"}, Budget: Budget{MaxDepth: 3, MaxPaths: 5}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Paths) != 0 {
		t.Fatalf("paths crossed graph scope: %+v", result.Paths)
	}
}

func TestQueryContextEnforcesTraversalBoundary(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	for _, node := range []*basetypes.Node{
		{ID: "source", Kind: basetypes.KindFunction, Language: "go"},
		{ID: "contract", Kind: basetypes.KindContract, Language: "go"},
		{ID: "target", Kind: basetypes.KindFunction, Language: "go"},
	} {
		if err := graph.AddNodeContext(ctx, node); err != nil {
			t.Fatal(err)
		}
	}
	for _, edge := range []*basetypes.Edge{{From: "source", To: "contract", Kind: basetypes.EdgeCalls}, {From: "contract", To: "target", Kind: basetypes.EdgeCalls}} {
		if err := graph.AddEdgeContext(ctx, edge); err != nil {
			t.Fatal(err)
		}
	}
	result, err := newEngine(graph).QueryContext(ctx, QueryRequest{
		Starts: []string{"source"}, Targets: []string{"target"}, Direction: querypolicy.DirectionForward,
		Policy: Policy{TraversalBoundary: querypolicy.TraversalBoundary{ContractNodes: querypolicy.BoundaryDeny}, Budget: Budget{MaxDepth: 3, MaxPaths: 5}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Paths) != 0 {
		t.Fatalf("paths crossed denied contract boundary: %+v", result.Paths)
	}
}
