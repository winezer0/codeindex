package graphquery

import (
	"context"
	"sync"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

func TestContextQueryEngineCanBeSharedConcurrently(t *testing.T) {
	graph := graph_memory.New()
	graph.AddBatchContext(context.Background(),
		[]*basetypes.Node{{ID: "source", Kind: basetypes.KindFunction}, {ID: "sink", Kind: basetypes.KindFunction}},
		[]*basetypes.Edge{{From: "source", To: "sink", Kind: basetypes.EdgeCalls}},
	)
	engine, err := NewContextQueryEngineWithContext(context.Background(), graph)
	if err != nil {
		t.Fatalf("NewContextQueryEngineWithContext() error = %v", err)
	}

	const workers = 8
	const iterations = 25
	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < iterations; i++ {
				result, queryErr := engine.QueryContext(context.Background(), QueryRequest{
					Starts: []string{"source"}, Targets: []string{"sink"}, Direction: DirectionBidirectional,
					Policy: Policy{AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, MaxDepth: 2, MaxPaths: 1},
				})
				if queryErr != nil {
					t.Errorf("QueryContext() error = %v", queryErr)
					return
				}
				if len(result.Paths) != 1 || len(result.Paths[0].Edges) != 1 {
					t.Errorf("QueryContext() paths = %#v", result.Paths)
					return
				}
			}
		}()
	}
	wg.Wait()
}
