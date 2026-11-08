package traverse

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

func TestQueryBetweenReportsNoPathGap(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "source"})
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "sink"})
	result, err := mustEngine(t, graph).QueryContext(context.Background(), QueryRequest{
		Starts: []string{"source"}, Targets: []string{"sink"}, Direction: querypolicy.DirectionBidirectional,
		Policy: Policy{Budget: Budget{MaxDepth: 2, MaxPaths: 2}},
	})
	if err != nil {
		t.Fatalf("QueryContext() error = %v", err)
	}
	if len(result.Paths) != 0 || len(result.Gaps) != 1 || result.Gaps[0].Code != graphquery.GapNoPath {
		t.Fatalf("result = %+v, want one no_path gap", result)
	}
}
func TestQueryBetweenReportsBoundedGap(t *testing.T) {
	graph := graph_memory.New()
	for _, id := range []string{"source", "middle", "sink"} {
		graph.AddNodeContext(context.Background(), &basetypes.Node{ID: id})
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "source", To: "middle", Kind: basetypes.EdgeCalls})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "middle", To: "sink", Kind: basetypes.EdgeCalls})
	result, err := mustEngine(t, graph).QueryContext(context.Background(), QueryRequest{
		Starts: []string{"source"}, Targets: []string{"sink"}, Direction: querypolicy.DirectionBidirectional,
		Policy: Policy{Budget: Budget{MaxDepth: 1, MaxPaths: 2}},
	})
	if err != nil {
		t.Fatalf("QueryContext() error = %v", err)
	}
	if !result.Truncated || len(result.Gaps) == 0 || !result.Gaps[0].Truncated {
		t.Fatalf("result = %+v, want a truncated gap", result)
	}
	if result.Truncation.Depth != 1 || len(result.Truncation.Reasons) != 1 || result.Truncation.Reasons[0] != graphquery.TruncationMaxDepth {
		t.Fatalf("truncation = %+v, want max_depth at depth 1", result.Truncation)
	}
}
