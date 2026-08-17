package graphquery

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

func TestCallPathTracerFindsMultipleShortestPaths(t *testing.T) {
	graph := graph_memory.New()
	graph.AddBatch([]*basetypes.Node{
		callPathNode("source"), callPathNode("left"), callPathNode("right"), callPathNode("target"),
	}, []*basetypes.Edge{
		callPathEdge("source", "left"), callPathEdge("left", "target"),
		callPathEdge("source", "right"), callPathEdge("right", "target"),
	})

	result, err := NewContextCallPathTracer(graph).Trace(context.Background(), "source", "target", CallPathPolicy{MaxDepth: 4, MaxPaths: 4, ScanBudget: 100})
	if err != nil {
		t.Fatalf("Trace: %v", err)
	}
	if result.Truncated || result.LowerBound != 2 || len(result.Paths) != 2 {
		t.Fatalf("result = %+v, want two complete shortest paths", result)
	}
	if got := result.Paths[0].Nodes; len(got) != 3 || got[0] != "source" || got[2] != "target" {
		t.Fatalf("first path = %v", got)
	}
}

func TestCallPathTracerReportsBoundaryGaps(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNode(callPathNode("source"))
	graph.AddEdge(callPathEdge("source", "external"))

	result, err := NewContextCallPathTracer(graph).Trace(context.Background(), "source", "missing", CallPathPolicy{MaxDepth: 2, MaxPaths: 2, ScanBudget: 10})
	if err != nil {
		t.Fatalf("Trace: %v", err)
	}
	if len(result.Gaps) != 1 || result.Gaps[0].Code != "target_not_found" {
		t.Fatalf("target gaps = %+v", result.Gaps)
	}

	result, err = NewContextCallPathTracer(graph).Trace(context.Background(), "source", "source", CallPathPolicy{})
	if err != nil || len(result.Paths) != 1 || len(result.Paths[0].Nodes) != 1 {
		t.Fatalf("self path = %+v, err=%v", result, err)
	}
}

func callPathNode(id string) *basetypes.Node {
	return &basetypes.Node{ID: id, Name: id, Kind: basetypes.KindFunction, FilePath: "main.go"}
}

func callPathEdge(from, to string) *basetypes.Edge {
	return &basetypes.Edge{From: from, To: to, Kind: basetypes.EdgeCalls, SourceFile: "main.go"}
}
