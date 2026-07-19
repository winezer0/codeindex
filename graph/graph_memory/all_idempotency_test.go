package graph_memory

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestAddNode_Idempotent 验证弹性工作向图中添加的不变性:
// N 次重复的 AddNode 调用收敛到与单次调用相同的 Stats()
// 和相同的二级索引内容。没有此保证,
// 加载快照后在其上重新运行 IndexCtx 的守护进程重启
// （不会先驱逐）会产生 N 倍的 byFile /
// byName / byRepo 切片条目 — B1 症状。
func TestAddNode_Idempotent(t *testing.T) {
	g := New()
	n := &basetypes.Node{
		ID:         "repo/a.go::Foo",
		Name:       "Foo",
		Kind:       basetypes.KindFunction,
		FilePath:   "repo/a.go",
		QualName:   "pkg.Foo",
		RepoPrefix: "repo",
	}

	g.AddNode(n)
	base := g.Stats()
	require.Equal(t, 1, base.TotalNodes)

	for i := 0; i < 10; i++ {
		g.AddNode(n)
	}

	got := g.Stats()
	assert.Equal(t, base.TotalNodes, got.TotalNodes,
		"duplicate AddNode must not grow node count")

	byFile := g.GetFileNodes("repo/a.go")
	assert.Len(t, byFile, 1, "byFile must not duplicate")
	byName := g.FindNodesByName("Foo")
	assert.Len(t, byName, 1, "byName must not duplicate")
	byRepo := g.GetRepoNodes("repo")
	assert.Len(t, byRepo, 1, "byRepo must not duplicate")
	assert.Equal(t, n, g.GetNodeByQualName("pkg.Foo"))
}

// TestAddEdge_Idempotent 是节点测试的边对应版本。在
// 相同的 (From, To, Kind, FilePath, Line) 下, 重复的 AddEdge 调用
// 收敛到单个邻接表条目。这就是使
// "每次守护进程重启边数翻倍" 症状消退的原因。
func TestAddEdge_Idempotent(t *testing.T) {
	g := New()
	g.AddNode(&basetypes.Node{ID: "a::A", Name: "A", Kind: basetypes.KindFunction, FilePath: "a"})
	g.AddNode(&basetypes.Node{ID: "b::B", Name: "B", Kind: basetypes.KindFunction, FilePath: "b"})

	e := &basetypes.Edge{From: "b::B", To: "a::A", Kind: basetypes.EdgeCalls, SourceFile: "b", Line: 7}
	for i := 0; i < 10; i++ {
		g.AddEdge(e)
	}

	assert.Equal(t, 1, g.EdgeCount(), "duplicate AddEdge must not grow edge count")
	assert.Len(t, g.GetOutEdges("b::B"), 1, "outEdges must have exactly one entry")
	assert.Len(t, g.GetInEdges("a::A"), 1, "inEdges must have exactly one entry")
}

// TestAddEdge_DifferentFromSameTo 保护 edgeKey 形状: 两个具有不同 From
// 但相同 (To, Kind, FilePath, Line) 的边必须都保留,
// 作为目标 inEdges 桶中的不同条目。
// sidecar 的早期版本从键中省略了 From,
// 导致两个这样的边在 inEdges[to] 索引处冲突 — 第二个
// AddEdge 覆盖了第一个, 下游 BFS 遍历丢失了一个
// 调用者。直到 From 被加入键中, 跨仓库影响才恢复。
func TestAddEdge_DifferentFromSameTo(t *testing.T) {
	g := New()
	g.AddNode(&basetypes.Node{ID: "target::T", Name: "T", Kind: basetypes.KindFunction, FilePath: "t"})
	g.AddNode(&basetypes.Node{ID: "caller1::C1", Name: "C1", Kind: basetypes.KindFunction, FilePath: "c1"})
	g.AddNode(&basetypes.Node{ID: "caller2::C2", Name: "C2", Kind: basetypes.KindFunction, FilePath: "c2"})

	// Both edges lack FilePath/Line — a common shape in tests that
	// construct synthetic graphs. Without From in the key they would
	// dedup to one inEdges entry.
	g.AddEdge(&basetypes.Edge{From: "caller1::C1", To: "target::T", Kind: basetypes.EdgeCalls})
	g.AddEdge(&basetypes.Edge{From: "caller2::C2", To: "target::T", Kind: basetypes.EdgeCalls})

	in := g.GetInEdges("target::T")
	assert.Len(t, in, 2, "two distinct callers must both appear in inEdges")
}

// TestAddEdge_LineDisambiguates 证明来自同一调用者到同一被调用者但不同行的
// 两个调用点都被保留 — 它们是不同的边, 不是重复的。
// 同一函数中的 `foo(); foo();` 必须在去重后存活。
func TestAddEdge_LineDisambiguates(t *testing.T) {
	g := New()
	g.AddNode(&basetypes.Node{ID: "a::A", Name: "A", Kind: basetypes.KindFunction, FilePath: "a"})
	g.AddNode(&basetypes.Node{ID: "b::B", Name: "B", Kind: basetypes.KindFunction, FilePath: "b"})

	g.AddEdge(&basetypes.Edge{From: "b::B", To: "a::A", Kind: basetypes.EdgeCalls, SourceFile: "b", Line: 7})
	g.AddEdge(&basetypes.Edge{From: "b::B", To: "a::A", Kind: basetypes.EdgeCalls, SourceFile: "b", Line: 11})

	assert.Equal(t, 2, g.EdgeCount(), "different lines must produce distinct edges")
}

// TestAddNode_Replace 验证使用更新后的 Meta 重新添加节点
// 会保留切片位置并原地替换指针。
// 这就是文件编辑后增量重建索引期间发生的
// "相同 ID, 新签名/新行" 情况。
func TestAddNode_Replace(t *testing.T) {
	g := New()
	n1 := &basetypes.Node{ID: "a::X", Name: "X", Kind: basetypes.KindFunction, FilePath: "a",
		Meta: map[string]any{basetypes.MetaSignature: "X()"}}
	g.AddNode(n1)

	n2 := &basetypes.Node{ID: "a::X", Name: "X", Kind: basetypes.KindFunction, FilePath: "a",
		Meta: map[string]any{basetypes.MetaSignature: "X(arg int)"}}
	g.AddNode(n2)

	got := g.GetNode("a::X")
	require.NotNil(t, got)
	assert.Equal(t, "X(arg int)", got.Meta[basetypes.MetaSignature],
		"replacement must install new pointer")
	assert.Len(t, g.GetFileNodes("a"), 1, "byFile must not grow on replace")
	assert.Len(t, g.FindNodesByName("X"), 1, "byName must not grow on replace")
	// The slice entry must be the new pointer — readers iterate byFile
	// and rely on it reflecting the current node state.
	assert.Same(t, n2, g.GetFileNodes("a")[0])
}

// TestAddNode_MigrateBuckets 验证当替换更改节点的 FilePath / Name / PkgName 时,
// 二级索引条目从旧桶移动到新桶。
// 没有此功能, 重命名（不常见但合法）会在两个桶中都留下幽灵条目。
func TestAddNode_MigrateBuckets(t *testing.T) {
	g := New()
	g.AddNode(&basetypes.Node{ID: "x::X", Name: "OldName", Kind: basetypes.KindFunction,
		FilePath: "old.go", RepoPrefix: "oldrepo", QualName: "pkg.Old"})
	g.AddNode(&basetypes.Node{ID: "x::X", Name: "NewName", Kind: basetypes.KindFunction,
		FilePath: "new.go", RepoPrefix: "newrepo", QualName: "pkg.New"})

	assert.Empty(t, g.GetFileNodes("old.go"), "old bucket must be emptied")
	assert.Len(t, g.GetFileNodes("new.go"), 1, "new bucket must have the entry")
	assert.Empty(t, g.FindNodesByName("OldName"))
	assert.Len(t, g.FindNodesByName("NewName"), 1)
	assert.Empty(t, g.GetRepoNodes("oldrepo"))
	assert.Len(t, g.GetRepoNodes("newrepo"), 1)
	assert.Nil(t, g.GetNodeByQualName("pkg.Old"))
	assert.NotNil(t, g.GetNodeByQualName("pkg.New"))
}

// TestAddNode_PreservesPkgNameOnEmptyDowngrade 固定预热 bug,
// 其中某些路径使用 PkgName="" 重新 AddNode 了已有的仓库标记节点 —
// 将它们从 byRepo[prefix] 中清除而不影响底层的 nodes 映射。
// 用户可见的症状: 对节点的图仍然存在的仓库的每仓库查询
// （RepoStats / GetRepoNodes / RepoMemoryEstimate）返回空。防御性修复:
// 非空的先前 PkgName 具有粘性 — 空的 new 值会提升为先前的值,
// 而不是被允许静默地将节点从其桶中剥离。
func TestAddNode_PreservesPkgNameOnEmptyDowngrade(t *testing.T) {
	g := New()
	original := &basetypes.Node{
		ID: "myrepo/file.go::Foo", Name: "Foo", Kind: basetypes.KindFunction,
		FilePath: "myrepo/file.go", RepoPrefix: "myrepo",
	}
	g.AddNode(original)
	require.Len(t, g.GetRepoNodes("myrepo"), 1, "node must land in byRepo at first add")

	// Re-add with empty PkgName (the buggy caller).
	g.AddNode(&basetypes.Node{
		ID: "myrepo/file.go::Foo", Name: "Foo", Kind: basetypes.KindFunction,
		FilePath: "myrepo/file.go",
		// PkgName intentionally empty.
	})

	assert.Len(t, g.GetRepoNodes("myrepo"), 1,
		"byRepo[myrepo] must still contain the node after empty-prefix re-add")
	assert.NotNil(t, g.GetNode("myrepo/file.go::Foo"),
		"node itself must still exist")
	assert.Equal(t, "myrepo", g.GetNode("myrepo/file.go::Foo").RepoPrefix,
		"RepoPrefix on the stored node must be preserved")
}

// TestEvictFile_SwapWithLast 练习基于 sidecar 的 swap-with-last
// 移除路径。每个文件使用足够多的节点, 使迭代顺序能够暴露出
// 追踪错误的 sidecar 位置。断言很简单: 驱逐后,
// 图中该文件的条目为空。
func TestEvictFile_SwapWithLast(t *testing.T) {
	g := New()
	for i := 0; i < 100; i++ {
		g.AddNode(&basetypes.Node{
			ID:       fmt.Sprintf("f.go::Sym%d", i),
			Name:     fmt.Sprintf("Sym%d", i),
			Kind:     basetypes.KindFunction,
			FilePath: "f.go",
		})
	}
	assert.Len(t, g.GetFileNodes("f.go"), 100)

	n, _ := g.EvictFile("f.go")
	assert.Equal(t, 100, n)
	assert.Empty(t, g.GetFileNodes("f.go"))
	assert.Equal(t, 0, g.NodeCount())
}

// TestRestartStability 模拟守护进程重启周期: 快照到新图
// （通过 AddNode/AddEdge 重放, 这就是 loadSnapshot 所做的）,
// 并验证 Stats() 与原始值匹配。多次重复以捕获任何跨重启漂移的状态。
//
// 在 sidecar 落地之前, Stats().TotalEdges 在每个周期翻倍;
// 之后, 不变性对任意 N 都成立。
func TestRestartStability(t *testing.T) {
	orig := buildRepresentativeGraph()
	want := orig.Stats()

	for cycle := 0; cycle < 5; cycle++ {
		replay := New()
		for _, n := range orig.AllNodes() {
			replay.AddNode(n)
		}
		for _, e := range orig.AllEdges() {
			replay.AddEdge(e)
		}

		// Simulate a second "IndexCtx on top" pass — this is what
		// the old warmup did after loadSnapshot. Without idempotent
		// writes, this pass doubles every edge.
		for _, n := range orig.AllNodes() {
			replay.AddNode(n)
		}
		for _, e := range orig.AllEdges() {
			replay.AddEdge(e)
		}

		got := replay.Stats()
		assert.Equal(t, want.TotalNodes, got.TotalNodes,
			"cycle %d: node count drifted", cycle)
		assert.Equal(t, want.TotalEdges, got.TotalEdges,
			"cycle %d: edge count drifted (B1 regression)", cycle)
	}
}

func buildRepresentativeGraph() *Graph {
	g := New()
	// Build a small call graph that stresses every secondary index:
	// multiple files, multiple names, multiple repos, calls + imports.
	files := []struct {
		path, repo string
	}{
		{"r1/a.go", "r1"},
		{"r1/b.go", "r1"},
		{"r2/c.go", "r2"},
	}
	for _, f := range files {
		for i := 0; i < 5; i++ {
			g.AddNode(&basetypes.Node{
				ID:         fmt.Sprintf("%s::Fn%d", f.path, i),
				Name:       fmt.Sprintf("Fn%d", i),
				Kind:       basetypes.KindFunction,
				FilePath:   f.path,
				RepoPrefix: f.repo,
			})
		}
	}
	// Add a few call edges between files.
	g.AddEdge(&basetypes.Edge{From: "r1/a.go::Fn0", To: "r1/b.go::Fn1", Kind: basetypes.EdgeCalls, SourceFile: "r1/a.go", Line: 10})
	g.AddEdge(&basetypes.Edge{From: "r1/a.go::Fn0", To: "r2/c.go::Fn2", Kind: basetypes.EdgeCalls, SourceFile: "r1/a.go", Line: 12})
	g.AddEdge(&basetypes.Edge{From: "r1/b.go::Fn3", To: "r2/c.go::Fn4", Kind: basetypes.EdgeCalls, SourceFile: "r1/b.go", Line: 5})
	return g
}

// TestReindexEdge_UpdatesSidecar 验证当解析器更改边的 To 字段时
// （UNRS::X → real::X）, ReindexEdge 迁移 inEdges 桶 + 两个 sidecar。
// 此处的 bug 会表现为解析后 GetInEdges 返回零条目,
// 或后续 AddEdge 因 sidecar 下的键已更改而拒绝去重。
func TestReindexEdge_UpdatesSidecar(t *testing.T) {
	g := New()
	g.AddNode(&basetypes.Node{ID: "a::A", Name: "A", Kind: basetypes.KindFunction, FilePath: "a"})
	g.AddNode(&basetypes.Node{ID: "b::B", Name: "B", Kind: basetypes.KindFunction, FilePath: "b"})
	g.AddNode(&basetypes.Node{ID: "UNRS::real", Name: "real", Kind: basetypes.KindFunction, FilePath: "u"})

	e := &basetypes.Edge{From: "a::A", To: "UNRS::real", Kind: basetypes.EdgeCalls, SourceFile: "a", Line: 3}
	g.AddEdge(e)

	require.Len(t, g.GetInEdges("UNRS::real"), 1)
	require.Len(t, g.GetInEdges("b::B"), 0)

	// Resolver-style mutation.
	oldTo := e.To
	e.To = "b::B"
	g.ReindexEdge(e, oldTo)

	assert.Len(t, g.GetInEdges("UNRS::real"), 0,
		"old target bucket must be emptied")
	assert.Len(t, g.GetInEdges("b::B"), 1,
		"new target bucket must hold the edge")

	// Adding the same edge with its NEW identity must dedup via the
	// updated sidecar — if ReindexEdge forgot to rewrite the
	// outEdgeIdx key, this would append a duplicate.
	g.AddEdge(e)
	assert.Equal(t, 1, g.EdgeCount(), "AddEdge after ReindexEdge must still dedup")
}

// TestRemoveEdgeFromBucket_SwappedEdgeWithMutatedTo 回归测试守护进程崩溃:
//
//	panic: runtime error: index out of range [N] with length N
//	  graph.addEdgeToBucket
//	  graph.(*Graph).ReindexEdge
//	  resolver.(*Resolver).ResolveAll
//
// 解析器的串行传递在获取分片锁之前就改变了 `j.edge.To = j.newTo`。
// 如果 removeEdgeFromBucket 中的 swap-with-last 落在
// 同一批次中 .To 已被修改的边上（例如同一桶中的另一个任务）,
// 重新计算 keyOf(swapped) 返回 NEW 键, 而 sidecar 在 ORIGINAL 键下
// 仍有一个指向已收缩切片之外的条目。下一个与该孤立键冲突的 AddEdge 会 panic。
//
// 修复方案将每个条目的插入时 edgeKey 存储在并行切片中
// （outEdgeKeys / inEdgeKeys）, 使 sidecar 更新独立于活跃的 Edge 结构体。
func TestRemoveEdgeFromBucket_SwappedEdgeWithMutatedTo(t *testing.T) {
	g := New()
	g.AddNode(&basetypes.Node{ID: "a::A", Name: "A", Kind: basetypes.KindFunction, FilePath: "a"})
	g.AddNode(&basetypes.Node{ID: "b::B", Name: "B", Kind: basetypes.KindFunction, FilePath: "b"})
	g.AddNode(&basetypes.Node{ID: "x::X", Name: "X", Kind: basetypes.KindFunction, FilePath: "x"})
	g.AddNode(&basetypes.Node{ID: "y::Y", Name: "Y", Kind: basetypes.KindFunction, FilePath: "y"})

	// Two edges share an unresolved bucket. We'll mutate eSwapped's To
	// out-of-band (mimicking the resolver's pre-lock mutation) before
	// removing eHead, forcing eSwapped to be the swap-with-last
	// element. With the bug, the sidecar update used keyOf(eSwapped)
	// — a different key than the one eSwapped was indexed under —
	// leaving a stale entry that pointed past the shrunk slice.
	const target = "UNRS::shared"
	eHead := &basetypes.Edge{From: "a::A", To: target, Kind: basetypes.EdgeCalls, SourceFile: "a", Line: 1}
	eSwapped := &basetypes.Edge{From: "b::B", To: target, Kind: basetypes.EdgeCalls, SourceFile: "b", Line: 2}
	g.AddEdge(eHead)
	g.AddEdge(eSwapped)
	require.Len(t, g.GetInEdges(target), 2)

	// Out-of-band mutation: eSwapped.To changes BUT we don't yet
	// ReindexEdge. This models the in-flight window in
	// resolver.go's serial pass.
	eSwapped.To = "x::X"

	// Now remove eHead via ReindexEdge — this triggers the swap that
	// previously corrupted the sidecar.
	oldHead := target
	eHead.To = "y::Y"
	g.ReindexEdge(eHead, oldHead)

	// With the bug, inEdgeIdx[target] still held an orphan entry under
	// eSwapped's ORIGINAL key (To=target) at position 1 — past the
	// now-shrunk slice (length 1, valid index only 0). Any subsequent
	// AddEdge whose key collides with that stale entry would do
	// `bucket[target][1] = newEdge` and panic with
	// "index out of range [1] with length 1".
	//
	// Construct exactly that collision: a fresh edge sharing
	// eSwapped's original (From, To, Kind, FilePath, Line) tuple,
	// which is what the resolver does when it pre-stages a duplicate
	// pending edge from another file at the same line.
	collision := &basetypes.Edge{From: "b::B", To: target, Kind: basetypes.EdgeCalls, SourceFile: "b", Line: 2}
	require.NotPanics(t, func() {
		g.AddEdge(collision)
	}, "addEdgeToBucket must not panic on a stale sidecar position")

	// eHead has been migrated to its new target.
	assert.Len(t, g.GetInEdges("y::Y"), 1, "eHead's new target should hold one edge")
}

// TestReindexEdge_OutEdgeKeysStayConsistent 回归测试守护进程预热 panic:
//
//	panic: runtime error: index out of range [61] with length 58
//	  graph.removeEdgeFromBucket
//	  graph.(*Graph).evictEdgesLocked
//	  graph.(*Graph).EvictFile
//	  indexer.(*Indexer).indexFile
//	  indexer.(*Indexer).IncrementalReindex
//
// 失败模式: ReindexEdge 更新 outEdgeIdx[oldKey→newKey],
// 但之前没有更新并行的 outEdgeKeys[pos] 切片。后续在同一个 outEdges 桶中
// 的 swap-with-last 移除读取 outEdgeKeys[swappedPos] — 找到过期的插入时键 —
// 并将该键重新插入到指向已交换槽位的 outEdgeIdx 中。
// outEdgeIdx 于是同时持有活跃的 newKey（仍指向原始交换前位置）和一个过期键条目。
// 下一个回到原始位置的操作发现切片已缩小到该位置之外并 panic。
//
// 修复方案: ReindexEdge 在更新 outEdgeIdx 的同时重写 outEdgeKeys[pos] = newKey,
// 使并行切片永远不会持有过期键。
func TestReindexEdge_OutEdgeKeysStayConsistent(t *testing.T) {
	g := New()
	g.AddNode(&basetypes.Node{ID: "a::A", Name: "A", Kind: basetypes.KindFunction, FilePath: "a"})
	g.AddNode(&basetypes.Node{ID: "t1", Name: "t1", Kind: basetypes.KindFunction, FilePath: "t1"})
	g.AddNode(&basetypes.Node{ID: "t2", Name: "t2", Kind: basetypes.KindFunction, FilePath: "t2"})
	g.AddNode(&basetypes.Node{ID: "t3", Name: "t3", Kind: basetypes.KindFunction, FilePath: "t3"})
	g.AddNode(&basetypes.Node{ID: "t2-prime", Name: "t2'", Kind: basetypes.KindFunction, FilePath: "t2p"})
	g.AddNode(&basetypes.Node{ID: "t2-prime-prime", Name: "t2''", Kind: basetypes.KindFunction, FilePath: "t2pp"})

	// Three edges share the same From, populating one outEdges bucket
	// with three slots. Distinct lines so the keys differ.
	e1 := &basetypes.Edge{From: "a::A", To: "t1", Kind: basetypes.EdgeCalls, SourceFile: "a", Line: 1}
	e2 := &basetypes.Edge{From: "a::A", To: "t2", Kind: basetypes.EdgeCalls, SourceFile: "a", Line: 2}
	e3 := &basetypes.Edge{From: "a::A", To: "t3", Kind: basetypes.EdgeCalls, SourceFile: "a", Line: 3}
	g.AddEdge(e1)
	g.AddEdge(e2)
	g.AddEdge(e3)
	require.Len(t, g.GetOutEdges("a::A"), 3)

	// ReindexEdge e2 — outEdgeKeys[1] would stay stale before the fix.
	oldTo := e2.To
	e2.To = "t2-prime"
	g.ReindexEdge(e2, oldTo)

	// Force a swap-with-last in the outEdges["a::A"] bucket by
	// removing e1. With the bug, this propagates the stale key for
	// slot 1 (e2's original key) into outEdgeIdx.
	require.True(t, g.RemoveEdge(e1.From, e1.To, e1.Kind))

	// ReindexEdge e2 a second time — drives outEdgeIdx into the
	// inconsistent state where it holds both the new key and the
	// stale key from the previous swap.
	oldTo = e2.To
	e2.To = "t2-prime-prime"
	g.ReindexEdge(e2, oldTo)

	// Removal that touches the bucket must NOT panic. With the bug,
	// removing e3 via its resolved key triggered
	// `slice[pos] = slice[last]` with pos past the shrunk slice.
	require.NotPanics(t, func() {
		g.RemoveEdge(e3.From, e3.To, e3.Kind)
	}, "swap-with-last after repeated ReindexEdge must not panic")

	// e2 still queryable at its final target — sanity check that the
	// bucket bookkeeping survived intact.
	out := g.GetOutEdges("a::A")
	require.Len(t, out, 1)
	assert.Equal(t, "t2-prime-prime", out[0].To)
}

// TestEvictFile_AfterReindex 通过守护进程实际命中的驱逐路径
// （EvictFile → evictEdgesLocked）回归测试相同的 panic, 而不是通过公共 RemoveEdge API。
// 该测试准备守护进程 panic 描述的确切损坏窗口:
//
//  1. 单个 From 上的多边 outEdges 桶。
//  2. 针对该桶中非最后一个槽位的 ReindexEdge — 该槽位的 outEdgeKeys
//     变得过期（仍持有变更前的键）。
//  3. 桶前部的 swap-with-last 移除将过期键拉入指向已交换位置的 outEdgeIdx。
//  4. 切片随后缩小到该位置之外。
//  5. 对重建索引边的新目标执行 EvictFile, 然后遍历 inEdges[该目标],
//     从 inEdgeKeys 获取仍正确的活跃键, 并在 From 桶上调用 removeEdgeFromBucket(outEdges, ...)。
//     存在该 bug 时, outEdgeIdx 仍持有指向已缩小切片之外的活跃键 → panic。
func TestEvictFile_AfterReindex(t *testing.T) {
	g := New()
	g.AddNode(&basetypes.Node{ID: "src/a.go::A", Name: "A", Kind: basetypes.KindFunction, FilePath: "src/a.go"})
	g.AddNode(&basetypes.Node{ID: "t1.go::T1", Name: "T1", Kind: basetypes.KindFunction, FilePath: "t1.go"})
	g.AddNode(&basetypes.Node{ID: "t2.go::T2", Name: "T2", Kind: basetypes.KindFunction, FilePath: "t2.go"})
	g.AddNode(&basetypes.Node{ID: "t3.go::T3", Name: "T3", Kind: basetypes.KindFunction, FilePath: "t3.go"})
	g.AddNode(&basetypes.Node{ID: "t2p.go::T2P", Name: "T2P", Kind: basetypes.KindFunction, FilePath: "t2p.go"})

	// Three outgoing edges from A — slot 1 is the one we'll reindex.
	e1 := &basetypes.Edge{From: "src/a.go::A", To: "t1.go::T1", Kind: basetypes.EdgeCalls, SourceFile: "src/a.go", Line: 1}
	e2 := &basetypes.Edge{From: "src/a.go::A", To: "t2.go::T2", Kind: basetypes.EdgeCalls, SourceFile: "src/a.go", Line: 2}
	e3 := &basetypes.Edge{From: "src/a.go::A", To: "t3.go::T3", Kind: basetypes.EdgeCalls, SourceFile: "src/a.go", Line: 3}
	g.AddEdge(e1)
	g.AddEdge(e2)
	g.AddEdge(e3)

	// Step 1: reindex e2's To. Without the fix, outEdgeKeys[1] keeps
	// the pre-mutation key while outEdgeIdx swaps to the new key.
	old := e2.To
	e2.To = "t2p.go::T2P"
	g.ReindexEdge(e2, old)

	// Step 2: evict T1 — its inEdges bucket holds e1; Phase 2 of
	// evictEdgesLocked calls removeEdgeFromBucket(outEdges["src/a.go::A"], k_for_e1).
	// Inside, swap-with-last picks slot 2's key (k_for_e3 — correct)
	// because slot 2 is what the swap consumes. So no panic yet, but
	// after the swap the bucket is shape [e3, e2] with outEdgeKeys
	// = [k_for_e3, STALE_pre-reindex_e2_key].
	require.NotPanics(t, func() { g.EvictFile("t1.go") })

	// Step 3: evict T3 — its inEdges bucket now points at the
	// swapped slot 0 (e3). removeEdgeFromBucket(outEdges, k_for_e3)
	// runs, swap-with-last picks up outEdgeKeys[1] which is the
	// STALE key. With the bug, that stale key gets re-inserted into
	// outEdgeIdx at position 0 alongside the still-live e2 key
	// (which now points at position 1, but the slice has shrunk to
	// length 1).
	require.NotPanics(t, func() { g.EvictFile("t3.go") })

	// Step 4: evict T2P. inEdges[T2P] holds e2 with inEdgeKeys
	// carrying the LIVE key (insertion via addEdgeToBucket during
	// ReindexEdge used the new key). removeEdgeFromBucket(outEdges
	// ["src/a.go::A"], LIVE_key) looks up outEdgeIdx[LIVE_key] = 1,
	// then tries slice[1] in a slice of length 1 → panic with the
	// bug, clean removal with the fix.
	require.NotPanics(t, func() {
		g.EvictFile("t2p.go")
	}, "EvictFile on the reindexed edge's new target must not panic on stale outEdgeIdx")

	// All edges removed — bucket should be empty.
	assert.Empty(t, g.GetOutEdges("src/a.go::A"), "outEdges bucket must drain after every target was evicted")
}

// edgeIdentityGraph builds a two-node graph with one A→B calls edge at
// the given Origin, returning the graph and the live in-graph edge.
func edgeIdentityGraph(t *testing.T, origin string) (*Graph, *basetypes.Edge) {
	t.Helper()
	g := New()
	g.AddNode(&basetypes.Node{ID: "p/a.go::A", Name: "A", Kind: basetypes.KindFunction, FilePath: "p/a.go"})
	g.AddNode(&basetypes.Node{ID: "p/b.go::B", Name: "B", Kind: basetypes.KindFunction, FilePath: "p/b.go"})
	g.AddEdge(&basetypes.Edge{From: "p/a.go::A", To: "p/b.go::B", Kind: basetypes.EdgeCalls, SourceFile: "p/a.go", Line: 7, Origin: origin})
	out := g.GetOutEdges("p/a.go::A")
	require.Len(t, out, 1)
	return g, out[0]
}

// TestSetEdgeProvenance_ChangesIdentityAndCounts 证明 SetEdgeProvenance
// 是边身份的删除后插入: 真正的 Origin 更改会翻转 IdentityHash
// 并将修订计数器恰好增加一,
// 而逻辑邻接表槽位不受影响。
func TestSetEdgeProvenance_ChangesIdentityAndCounts(t *testing.T) {
	g, e := edgeIdentityGraph(t, basetypes.OriginTextMatched)
	require.Equal(t, 0, g.EdgeIdentityRevisions(), "fresh graph has no provenance churn")

	before := e.IdentityHash()
	changed := g.SetEdgeProvenance(e, basetypes.OriginLSPResolved)

	assert.True(t, changed, "upgrading Origin must report an identity change")
	assert.Equal(t, basetypes.OriginLSPResolved, e.Origin, "Origin must be applied")
	assert.NotEqual(t, before, e.IdentityHash(), "identity hash must change with Origin")
	assert.Equal(t, 1, g.EdgeIdentityRevisions(), "exactly one revision recorded")

	// The logical edge is unchanged — same single adjacency entry.
	assert.Len(t, g.GetOutEdges("p/a.go::A"), 1, "outEdges count must not change")
	assert.Len(t, g.GetInEdges("p/b.go::B"), 1, "inEdges count must not change")
}

// TestSetEdgeProvenance_NoOpWhenOriginUnchanged 证明 SetEdgeProvenance
// 调用实际上未更改 Origin 时是空操作: 身份稳定,
// 计数器不受影响, 返回值为 false。
func TestSetEdgeProvenance_NoOpWhenOriginUnchanged(t *testing.T) {
	g, e := edgeIdentityGraph(t, basetypes.OriginASTResolved)
	before := e.IdentityHash()

	changed := g.SetEdgeProvenance(e, basetypes.OriginASTResolved)

	assert.False(t, changed, "setting Origin to its current value is a no-op")
	assert.Equal(t, before, e.IdentityHash(), "identity hash must be stable on a no-op")
	assert.Equal(t, 0, g.EdgeIdentityRevisions(), "a no-op must not bump the counter")
}

// TestSetEdgeProvenance_RederivesTierWhenSet 确认 Tier — 边上唯一的
// Origin 派生标签 — 在已填充时被重新计算,
// 在未设置时保持为空（内存默认值）。
func TestSetEdgeProvenance_RederivesTierWhenSet(t *testing.T) {
	// Tier already set: must be re-derived from the new Origin.
	g, e := edgeIdentityGraph(t, basetypes.OriginTextMatched)
	e.Tier = basetypes.OriginToTier(basetypes.OriginTextMatched)
	g.SetEdgeProvenance(e, basetypes.OriginLSPResolved)
	assert.Equal(t, basetypes.OriginToTier(basetypes.OriginLSPResolved), e.Tier, "populated Tier must track the new Origin")

	// Tier left empty: must stay empty rather than start being stamped.
	g2, e2 := edgeIdentityGraph(t, basetypes.OriginTextMatched)
	g2.SetEdgeProvenance(e2, basetypes.OriginLSPResolved)
	assert.Equal(t, "", e2.Tier, "an unset Tier must remain unset")
}

// TestAddEdge_ReaddWithUpgradedOriginCounts 证明第二种变更路径:
// 使用相同逻辑键但升级后的 Origin（解析器的基于 AddEdge 的升级路径）
// 重新添加边, 会原地替换槽位并计为一次身份修订 —
// 且不会创建重复的并行边。
func TestAddEdge_ReaddWithUpgradedOriginCounts(t *testing.T) {
	g, _ := edgeIdentityGraph(t, basetypes.OriginTextMatched)
	require.Equal(t, 0, g.EdgeIdentityRevisions())

	// Re-add the same logical edge with a stronger Origin.
	g.AddEdge(&basetypes.Edge{From: "p/a.go::A", To: "p/b.go::B", Kind: basetypes.EdgeCalls, SourceFile: "p/a.go", Line: 7, Origin: basetypes.OriginLSPResolved})

	assert.Equal(t, 1, g.EdgeCount(), "re-add must not create a parallel edge")
	assert.Len(t, g.GetOutEdges("p/a.go::A"), 1, "still one outEdge")
	assert.Len(t, g.GetInEdges("p/b.go::B"), 1, "still one inEdge")
	assert.Equal(t, 1, g.EdgeIdentityRevisions(), "the Origin upgrade on re-add must be counted once")
	assert.Equal(t, basetypes.OriginLSPResolved, g.GetOutEdges("p/a.go::A")[0].Origin, "newer Origin wins")
}

// TestAddEdge_ReaddWithSameOriginDoesNotCount 证明携带相同 Origin 的
// 幂等重新添加不会被误认为是来源变更。
func TestAddEdge_ReaddWithSameOriginDoesNotCount(t *testing.T) {
	g, _ := edgeIdentityGraph(t, basetypes.OriginASTResolved)
	for i := 0; i < 5; i++ {
		g.AddEdge(&basetypes.Edge{From: "p/a.go::A", To: "p/b.go::B", Kind: basetypes.EdgeCalls, SourceFile: "p/a.go", Line: 7, Origin: basetypes.OriginASTResolved})
	}
	assert.Equal(t, 1, g.EdgeCount(), "idempotent re-add must not grow the edge count")
	assert.Equal(t, 0, g.EdgeIdentityRevisions(), "re-add with an unchanged Origin is not a revision")
}

// TestVerifyEdgeIdentities_PassesOnNormalGraph 证明仅通过批准的变更路径
// （AddEdge, SetEdgeProvenance）构建的图在内部是一致的 —
// 出边和入边视图在每个边携带来源的身份上保持一致。
func TestVerifyEdgeIdentities_PassesOnNormalGraph(t *testing.T) {
	g := New()
	for _, id := range []string{"p/a.go::A", "p/b.go::B", "p/c.go::C"} {
		g.AddNode(&basetypes.Node{ID: id, Name: id, Kind: basetypes.KindFunction, FilePath: id})
	}
	g.AddEdge(&basetypes.Edge{From: "p/a.go::A", To: "p/b.go::B", Kind: basetypes.EdgeCalls, SourceFile: "p/a.go", Line: 3, Origin: basetypes.OriginTextMatched})
	g.AddEdge(&basetypes.Edge{From: "p/a.go::A", To: "p/c.go::C", Kind: basetypes.EdgeCalls, SourceFile: "p/a.go", Line: 4, Origin: basetypes.OriginASTResolved})
	g.AddEdge(&basetypes.Edge{From: "p/b.go::B", To: "p/c.go::C", Kind: basetypes.EdgeReferences, SourceFile: "p/b.go", Line: 9})

	require.NoError(t, g.VerifyEdgeIdentities(), "freshly built graph must be identity-consistent")

	// A sanctioned provenance change keeps the graph consistent.
	out := g.GetOutEdges("p/a.go::A")
	require.NotEmpty(t, out)
	g.SetEdgeProvenance(out[0], basetypes.OriginLSPResolved)
	require.NoError(t, g.VerifyEdgeIdentities(), "SetEdgeProvenance must preserve identity consistency")
}

// TestVerifyEdgeIdentities_CatchesDivergentOrigin 证明验证器并非空洞的:
// 当边的 Origin 仅在一个邻接视图上被更改时
// （变异复制边而非通过 SetEdgeProvenance 路由的失败模式）,
// VerifyEdgeIdentities 会报告不一致。
func TestVerifyEdgeIdentities_CatchesDivergentOrigin(t *testing.T) {
	g := New()
	g.AddNode(&basetypes.Node{ID: "p/a.go::A", Name: "A", Kind: basetypes.KindFunction, FilePath: "p/a.go"})
	g.AddNode(&basetypes.Node{ID: "p/b.go::B", Name: "B", Kind: basetypes.KindFunction, FilePath: "p/b.go"})
	g.AddEdge(&basetypes.Edge{From: "p/a.go::A", To: "p/b.go::B", Kind: basetypes.EdgeCalls, SourceFile: "p/a.go", Line: 7, Origin: basetypes.OriginTextMatched})
	require.NoError(t, g.VerifyEdgeIdentities())

	// Simulate the bug: the in-edge bucket gets a *different* edge
	// object whose Origin diverges from the out-edge view. addEdgeToBucket
	// keys on the Origin-free logical key, so this overwrites the slot
	// with a copy rather than appending.
	sTo := g.shardFor("p/b.go::B")
	sTo.mu.Lock()
	divergent := &basetypes.Edge{From: "p/a.go::A", To: "p/b.go::B", Kind: basetypes.EdgeCalls, SourceFile: "p/a.go", Line: 7, Origin: basetypes.OriginLSPResolved}
	addEdgeToBucket(sTo.inEdges, sTo.inEdgeKeys, sTo.inEdgeIdx, "p/b.go::B", divergent)
	sTo.mu.Unlock()

	err := g.VerifyEdgeIdentities()
	require.Error(t, err, "a divergent-Origin edge across adjacency views must be caught")
	assert.Contains(t, err.Error(), "p/a.go::A", "the error must name the offending edge")
}
