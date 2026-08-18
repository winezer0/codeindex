package graph_memory

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestReindexEdge_ConcurrentAddEdge reproduces the "concurrent map read and map write" crash
// that occurs in production when two MCP handlers simultaneously trigger ensureFresh → indexFile:
// one calls AddEdge on the From shard while the other calls ReindexEdge and mutates From's
// outEdgeIdx without holding From's lock.
// Running with `-race` gives the most sensitive detection; even without -race, the runtime
// map guard reliably triggers a panic at this point.
func TestReindexEdge_ConcurrentAddEdge(t *testing.T) {
	g := New()

	const n = 200
	for i := range n {
		g.AddNodeContext(context.Background(), &basetypes.Node{ID: fmt.Sprintf("from%d::F", i), Name: "F", Kind: basetypes.KindFunction, FilePath: "f"})
		g.AddNodeContext(context.Background(), &basetypes.Node{ID: fmt.Sprintf("to%d::T", i), Name: "T", Kind: basetypes.KindFunction, FilePath: "t"})
		g.AddNodeContext(context.Background(), &basetypes.Node{ID: fmt.Sprintf("alt%d::A", i), Name: "A", Kind: basetypes.KindFunction, FilePath: "a"})
	}

	var wg sync.WaitGroup
	wg.Add(2)

	// Writer A: AddEdge against the From shards.
	go func() {
		defer wg.Done()
		for round := range 50 {
			for i := range n {
				g.AddEdgeContext(context.Background(), &basetypes.Edge{
					From:       fmt.Sprintf("from%d::F", i),
					To:         fmt.Sprintf("to%d::T", i),
					Kind:       basetypes.EdgeCalls,
					SourceFile: "f",
					Line:       round,
				})
			}
		}
	}()

	// Writer B: ReindexEdge, retargeting onto a different shard each
	// round — this is the resolver path that would collide with A.
	go func() {
		defer wg.Done()
		for round := range 50 {
			for i := range n {
				e := &basetypes.Edge{
					From:       fmt.Sprintf("from%d::F", i),
					To:         fmt.Sprintf("to%d::T", i),
					Kind:       basetypes.EdgeCalls,
					SourceFile: "f",
					Line:       round + 1000,
				}
				g.AddEdgeContext(context.Background(), e)
				oldKey := basetypes.EdgeKeyOf(e)
				e.To = fmt.Sprintf("alt%d::A", i)
				if err := g.ReindexEdgeByKeyContext(context.Background(), oldKey, e); err != nil {
					t.Errorf("ReindexEdgeByKey: %v", err)
				}
			}
		}
	}()

	wg.Wait()
}
