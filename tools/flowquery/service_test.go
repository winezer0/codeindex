package flowquery

import (
	"context"
	"testing"

	graphmemory "github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graphquery"
	querycompose "github.com/winezer0/codeindex/graph/graphquery/compose"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func TestServiceQueriesSelectedProfile(t *testing.T) {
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
	service, err := New(graph, func(ctx context.Context) (graphquery.TraversalQuery, error) {
		engine, buildErr := querycompose.NewEngine(ctx, graph)
		if buildErr != nil {
			return nil, buildErr
		}
		return engine.Traverse, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := service.Query(ctx, toolscontract.FlowPathRequest{
		SourceIDs: []string{"source"}, TargetIDs: []string{"sink"},
		Profile: basetypes.FlowTaint, MaxDepth: 4, Limit: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Paths) != 1 || len(result.Paths[0].Edges) != 2 {
		t.Fatalf("paths = %+v, want one mixed call/data path", result.Paths)
	}
	if len(result.Pairs) != 1 || result.Pairs[0].State != toolscontract.FlowPairFound {
		t.Fatalf("pairs = %+v, want found", result.Pairs)
	}
	if result.Profile != basetypes.FlowTaint || result.Budget.MaxDepth != 4 || result.AnalysisRevision.ParserContractRevision == 0 {
		t.Fatalf("metadata = profile:%q budget:%+v revision:%+v", result.Profile, result.Budget, result.AnalysisRevision)
	}
}

func TestServiceReportsNotFoundWithinBudget(t *testing.T) {
	ctx := context.Background()
	graph := graphmemory.New()
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{{ID: "source", Kind: basetypes.KindFunction}, {ID: "sink", Kind: basetypes.KindFunction}}, nil); err != nil {
		t.Fatal(err)
	}
	service, err := New(graph, func(ctx context.Context) (graphquery.TraversalQuery, error) {
		engine, buildErr := querycompose.NewEngine(ctx, graph)
		if buildErr != nil {
			return nil, buildErr
		}
		return engine.Traverse, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Query(ctx, toolscontract.FlowPathRequest{SourceIDs: []string{"source"}, TargetIDs: []string{"sink"}, Profile: basetypes.FlowCall})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Pairs) != 1 || result.Pairs[0].State != toolscontract.FlowPairNotFoundWithinBudget {
		t.Fatalf("pairs = %+v gaps=%+v truncated=%t", result.Pairs, result.Gaps, result.Truncated)
	}
}

func TestServiceReportsScopedEndpointOutsideFilter(t *testing.T) {
	ctx := context.Background()
	graph := graphmemory.New()
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{
		{ID: "source", Kind: basetypes.KindFunction, WorkspaceID: "a"},
		{ID: "sink", Kind: basetypes.KindFunction, WorkspaceID: "b"},
	}, nil); err != nil {
		t.Fatal(err)
	}
	service, err := New(graph, func(context.Context) (graphquery.TraversalQuery, error) {
		t.Fatal("traversal must not run for an invalid scoped endpoint")
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Query(ctx, toolscontract.FlowPathRequest{
		SourceIDs: []string{"source"}, TargetIDs: []string{"sink"},
		Profile: basetypes.FlowCall, WorkspaceID: "a",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Pairs) != 1 || result.Pairs[0].State != toolscontract.FlowPairTargetMissing {
		t.Fatalf("pairs = %+v, want target_missing", result.Pairs)
	}
}
