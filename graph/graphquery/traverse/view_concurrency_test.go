package traverse

import (
	"context"
	"sync"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

func TestContextEngineCanBeSharedConcurrently(t *testing.T) {
	graph := graph_memory.New()
	graph.AddBatchContext(context.Background(),
		[]*basetypes.Node{{ID: "source", Kind: basetypes.KindFunction}, {ID: "sink", Kind: basetypes.KindFunction}},
		[]*basetypes.Edge{{From: "source", To: "sink", Kind: basetypes.EdgeCalls}},
	)
	engine, err := NewEngine(context.Background(), graph)
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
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
					Starts: []string{"source"}, Targets: []string{"sink"}, Direction: querypolicy.DirectionBidirectional,
					Policy: Policy{Budget: Budget{MaxDepth: 2, MaxPaths: 1}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}},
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
