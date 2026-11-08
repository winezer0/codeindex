package flowquery

import (
	"context"
	"errors"
	"testing"

	graphmemory "github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graphquery"
	querycompose "github.com/winezer0/codeindex/graph/graphquery/compose"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func TestCanonicalQueriesOwnRevisionAndCancellationValidation(t *testing.T) {
	ctx := context.Background()
	graph := graphmemory.New()
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{{ID: "source", Kind: basetypes.KindFunction}, {ID: "sink", Kind: basetypes.KindFunction}}, nil); err != nil {
		t.Fatal(err)
	}
	engine, err := querycompose.NewEngine(ctx, graph)
	if err != nil {
		t.Fatal(err)
	}
	service, err := New(graph, func(context.Context) (graphquery.TraversalQuery, error) { return engine.Traverse, nil })
	if err != nil {
		t.Fatal(err)
	}
	request := toolscontract.FlowPathRequest{
		SourceIDs: []string{"source"},
		TargetIDs: []string{"sink"},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall,
			ExpectedRevision: "stale",
		},
	}
	if _, err := service.Execute(ctx, request); !errors.Is(err, toolscontract.ErrRevisionMismatch) {
		t.Fatalf("pair revision error = %v", err)
	}
	if _, err := service.QueryNeighborhood(ctx, NeighborhoodRequest{RootIDs: []string{"source"}, Direction: querypolicy.DirectionForward, Flow: request}); !errors.Is(err, toolscontract.ErrRevisionMismatch) {
		t.Fatalf("neighborhood revision error = %v", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	request.ExpectedRevision = ""
	if _, err := service.Execute(cancelled, request); !errors.Is(err, context.Canceled) {
		t.Fatalf("pair cancellation error = %v", err)
	}
	if _, err := service.QueryNeighborhood(cancelled, NeighborhoodRequest{RootIDs: []string{"source"}, Direction: querypolicy.DirectionForward, Flow: request}); !errors.Is(err, context.Canceled) {
		t.Fatalf("neighborhood cancellation error = %v", err)
	}
}

func TestMergeZeroHopPathsPrioritizesIdentityPath(t *testing.T) {
	paths := []graphquery.Path{{Nodes: []string{"source", "sink"}}}
	got := mergeZeroHopPaths(paths, []string{"same", "source"}, []string{"same", "sink"}, 1)
	if len(got) != 1 || len(got[0].Nodes) != 1 || got[0].Nodes[0] != "same" {
		t.Fatalf("paths = %#v", got)
	}
}

func TestQueryNeighborhoodSharesCanonicalPolicyAndEndpointFiltering(t *testing.T) {
	ctx := context.Background()
	graph := graphmemory.New()
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{
		{ID: "source", Kind: basetypes.KindFunction, Language: "go"},
		{ID: "sink", Kind: basetypes.KindFunction, Language: "go"},
	}, []*basetypes.Edge{{From: "source", To: "sink", Kind: basetypes.EdgeCalls}}); err != nil {
		t.Fatal(err)
	}
	engine, err := querycompose.NewEngine(ctx, graph)
	if err != nil {
		t.Fatal(err)
	}
	service, err := New(graph, func(context.Context) (graphquery.TraversalQuery, error) { return engine.Traverse, nil })
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.QueryNeighborhood(ctx, NeighborhoodRequest{
		RootIDs: []string{"source"}, Direction: querypolicy.DirectionForward,
		Flow: toolscontract.FlowPathRequest{
			FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall,
				Languages: []string{"go"},
				MaxDepth:  1,
				Limit:     4,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Existing["source"] || len(result.Query.Paths) != 1 || len(result.Query.Paths[0].Edges) != 1 {
		t.Fatalf("neighborhood result = %#v", result)
	}
	if result.Policy.Profile != basetypes.FlowCall || result.Policy.Budget.MaxDepth != 1 {
		t.Fatalf("effective policy = %#v", result.Policy)
	}
}

func TestPairResultsMarksUnfinishedPairsNotEvaluated(t *testing.T) {
	result := toolscontract.FlowPathResult{
		FlowEvidence: toolscontract.FlowEvidence{Paths: []toolscontract.GraphPath{{NodeIDs: []string{"source-a", "sink"}}},
			Truncated:        true,
			TruncationReason: graphquery.TruncationPathBudget,
		},
	}
	pairs := pairResults([]string{"source-a", "source-b"}, []string{"sink"}, map[string]bool{"source-a": true, "source-b": true, "sink": true}, result)
	if len(pairs) != 2 || pairs[0].State != toolscontract.FlowPairFound || pairs[1].State != toolscontract.FlowPairNotEvaluated {
		t.Fatalf("pairs = %+v", pairs)
	}
}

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
	result, err := service.Query(ctx, toolscontract.FlowPathRequest{
		SourceIDs:        []string{"source"},
		TargetIDs:        []string{"sink"},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Pairs) != 1 || result.Pairs[0].State != toolscontract.FlowPairNoPath {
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
		SourceIDs: []string{"source"},
		TargetIDs: []string{"sink"},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall,
			WorkspaceID: "a",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Pairs) != 1 || result.Pairs[0].State != toolscontract.FlowPairTargetMissing {
		t.Fatalf("pairs = %+v, want target_missing", result.Pairs)
	}
}
