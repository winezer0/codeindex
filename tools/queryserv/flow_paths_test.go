package queryserv

import (
	"context"
	"testing"

	graphmemory "github.com/winezer0/codeindex/graph/graph_memory"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func TestQueryFlowPathsUsesSelectedCanonicalProfile(t *testing.T) {
	ctx := context.Background()
	graph := graphmemory.New()
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{
		{ID: "source", Kind: basetypes.KindFunction},
		{ID: "middle", Kind: basetypes.KindFunction},
		{ID: "sink", Kind: basetypes.KindParam},
	}, []*basetypes.Edge{
		{From: "source", To: "middle", Kind: basetypes.EdgeCalls},
		{From: "middle", To: "sink", Kind: basetypes.EdgeValueFlow},
	}); err != nil {
		t.Fatal(err)
	}
	service, err := NewService(graph)
	if err != nil {
		t.Fatal(err)
	}

	taint, err := service.QueryFlowPaths(ctx, toolscontract.FlowPathRequest{
		SourceIDs: []string{"source"},
		TargetIDs: []string{"sink"},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint,
			MaxDepth: 4,
			Limit:    2,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(taint.Paths) != 1 {
		t.Fatalf("taint paths = %+v, want one mixed call/data path", taint.Paths)
	}
	if got := edgeStrings("", taint.Paths[0].Edges); len(got) != 2 || got[0] != "source-calls-middle" || got[1] != "middle-value_flow-sink" {
		t.Fatalf("taint edges = %v", got)
	}

	call, err := service.QueryFlowPaths(ctx, toolscontract.FlowPathRequest{
		SourceIDs: []string{"source"},
		TargetIDs: []string{"sink"},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall,
			MaxDepth: 4,
			Limit:    2,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(call.Paths) != 0 {
		t.Fatalf("call paths = %+v, want no path through data-flow edge", call.Paths)
	}
}
