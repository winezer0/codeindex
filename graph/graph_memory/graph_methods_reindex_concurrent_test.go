package graph_memory

import (
	"fmt"
	"sync"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestReindexEdge_ConcurrentAddEdge 复现生产环境中两个 MCP 处理器同时
// 触发 ensureFresh → indexFile 时出现的 "concurrent map read
// and map write" 崩溃: 一个调用 AddEdge 在 From 分片上,
// 另一个调用 ReindexEdge 在没有锁定 From 的情况下修改 From 的 outEdgeIdx。
// 使用 `-race` 运行可获得最敏锐的检测; 即使没有 -race,
// 运行时 map 守卫也会可靠地在此处触发 panic。
func TestReindexEdge_ConcurrentAddEdge(t *testing.T) {
	g := New()

	const n = 200
	for i := range n {
		g.AddNode(&basetypes.Node{ID: fmt.Sprintf("from%d::F", i), Name: "F", Kind: basetypes.KindFunction, FilePath: "f"})
		g.AddNode(&basetypes.Node{ID: fmt.Sprintf("to%d::T", i), Name: "T", Kind: basetypes.KindFunction, FilePath: "t"})
		g.AddNode(&basetypes.Node{ID: fmt.Sprintf("alt%d::A", i), Name: "A", Kind: basetypes.KindFunction, FilePath: "a"})
	}

	var wg sync.WaitGroup
	wg.Add(2)

	// Writer A: AddEdge against the From shards.
	go func() {
		defer wg.Done()
		for round := range 50 {
			for i := range n {
				g.AddEdge(&basetypes.Edge{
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
				g.AddEdge(e)
				oldTo := e.To
				e.To = fmt.Sprintf("alt%d::A", i)
				g.ReindexEdge(e, oldTo)
			}
		}
	}()

	wg.Wait()
}
