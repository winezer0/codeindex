package graphquery

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

func TestQueryBetweenReportsNoPathGap(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNode(&basetypes.Node{ID: "source"})
	graph.AddNode(&basetypes.Node{ID: "sink"})

	result, err := NewDefaultQueryEngine(graph).QueryContext(context.Background(), QueryRequest{
		Starts: []string{"source"}, Targets: []string{"sink"}, Direction: DirectionBidirectional,
		Policy: Policy{MaxDepth: 2, MaxPaths: 2},
	})
	if err != nil {
		t.Fatalf("QueryContext() error = %v", err)
	}
	if len(result.Paths) != 0 || len(result.Gaps) != 1 || result.Gaps[0].Code != "no_path" {
		t.Fatalf("result = %+v, want one no_path gap", result)
	}
}

func TestQueryBetweenReportsBoundedGap(t *testing.T) {
	graph := graph_memory.New()
	for _, id := range []string{"source", "middle", "sink"} {
		graph.AddNode(&basetypes.Node{ID: id})
	}
	graph.AddEdge(&basetypes.Edge{From: "source", To: "middle", Kind: basetypes.EdgeCalls})
	graph.AddEdge(&basetypes.Edge{From: "middle", To: "sink", Kind: basetypes.EdgeCalls})

	result, err := NewDefaultQueryEngine(graph).QueryContext(context.Background(), QueryRequest{
		Starts: []string{"source"}, Targets: []string{"sink"}, Direction: DirectionBidirectional,
		Policy: Policy{MaxDepth: 1, MaxPaths: 2},
	})
	if err != nil {
		t.Fatalf("QueryContext() error = %v", err)
	}
	if !result.Truncated || len(result.Gaps) == 0 || !result.Gaps[0].Truncated {
		t.Fatalf("result = %+v, want a truncated gap", result)
	}
}
