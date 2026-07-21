package query

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// new-format stub node IDs generated via ToNode for stdlib symbols.
var (
	stubOSExecCommand   = basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Command", PkgName: "os/exec", Language: "go", IsResolved: true}.ToNodeID()
	stubNetHTTPGet      = basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Get", PkgName: "net/http", Language: "go", IsResolved: true}.ToNodeID()
	stubFmtPrintln      = basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Println", PkgName: "fmt", Language: "go", IsResolved: true}.ToNodeID()
	stubOtherPkgCommand = basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Command", PkgName: "other/pkg", Language: "go", IsResolved: true}.ToNodeID()
)

// newChainGraph 构造 A→B→C→D 线性链。
func newChainGraph(t *testing.T) *graph_memory.Graph {
	t.Helper()
	g := graph_memory.New()
	for _, id := range []string{"fn:A", "fn:B", "fn:C", "fn:D"} {
		g.AddNode(&basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: id[3:], Language: "go"})
	}
	for _, pair := range [][2]string{{"fn:A", "fn:B"}, {"fn:B", "fn:C"}, {"fn:C", "fn:D"}} {
		g.AddEdge(&basetypes.Edge{From: pair[0], To: pair[1], Kind: basetypes.EdgeCalls, Tier: "ast"})
	}
	return g
}

// TestWalkBudgeted_MaxNodesTruncation 验证 MaxNodes 截断标记。
func TestWalkBudgeted_MaxNodesTruncation(t *testing.T) {
	g := newChainGraph(t)
	sg, err := WalkBudgeted(g, "fn:A", WalkForward, WalkOptions{MaxDepth: 5, MaxNodes: 2})
	require.NoError(t, err)
	assert.True(t, sg.Truncated, "节点数达上限应标记截断")
	assert.LessOrEqual(t, len(sg.Nodes), 2)
}

// TestWalkBudgeted_MaxDepthZero 验证 MaxDepth=0 仅返回起点。
func TestWalkBudgeted_MaxDepthZero(t *testing.T) {
	g := newChainGraph(t)
	sg, err := WalkBudgeted(g, "fn:A", WalkForward, WalkOptions{MaxDepth: 0})
	require.NoError(t, err)
	assert.Len(t, sg.Nodes, 1)
	assert.Empty(t, sg.Edges)
}

// TestWalkBudgeted_EmptyEdgeKinds 验证空 EdgeKinds 不过滤（返回所有边类型）。
func TestWalkBudgeted_EmptyEdgeKinds(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "fn:X", Kind: basetypes.KindFunction, Name: "X", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "fn:Y", Kind: basetypes.KindFunction, Name: "Y", Language: "go"})
	g.AddEdge(&basetypes.Edge{From: "fn:X", To: "fn:Y", Kind: basetypes.EdgeCalls, Tier: "ast"})
	g.AddEdge(&basetypes.Edge{From: "fn:X", To: "fn:Y", Kind: basetypes.EdgeValueFlow, Tier: "ast"})
	sg, err := WalkBudgeted(g, "fn:X", WalkForward, WalkOptions{MaxDepth: 1})
	require.NoError(t, err)
	assert.Len(t, sg.Edges, 2, "空 EdgeKinds 应返回两种边类型")
}

// TestWalkBudgeted_NotFound 验证起点不存在返回错误。
func TestWalkBudgeted_NotFound(t *testing.T) {
	g := newChainGraph(t)
	_, err := WalkBudgeted(g, "fn:不存在", WalkForward, WalkOptions{MaxDepth: 3})
	require.Error(t, err)
	_, ok := err.(*NodeNotFoundError)
	assert.True(t, ok, "应返回 NodeNotFoundError")
}

// TestWalkBudgeted_Backward 验证反向遍历 D→C→B→A。
func TestWalkBudgeted_Backward(t *testing.T) {
	g := newChainGraph(t)
	sg, err := WalkBudgeted(g, "fn:D", WalkBackward, WalkOptions{MaxDepth: 3})
	require.NoError(t, err)
	ids := func() []string {
		out := make([]string, 0, len(sg.Nodes))
		for _, n := range sg.Nodes {
			out = append(out, n.ID)
		}
		return out
	}()
	assert.Contains(t, ids, "fn:C")
	assert.Contains(t, ids, "fn:B")
	assert.Contains(t, ids, "fn:A")
}

// TestFindPaths_Diamond 验证菱形依赖发现多条路径。
// A→B→D, A→C→D 应找到 2 条 A 到 D 的路径。
func TestFindPaths_Diamond(t *testing.T) {
	g := graph_memory.New()
	for _, id := range []string{"fn:A", "fn:B", "fn:C", "fn:D"} {
		g.AddNode(&basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: id[3:], Language: "go"})
	}
	g.AddEdge(&basetypes.Edge{From: "fn:A", To: "fn:B", Kind: basetypes.EdgeCalls, Tier: "ast"})
	g.AddEdge(&basetypes.Edge{From: "fn:A", To: "fn:C", Kind: basetypes.EdgeCalls, Tier: "ast"})
	g.AddEdge(&basetypes.Edge{From: "fn:B", To: "fn:D", Kind: basetypes.EdgeCalls, Tier: "ast"})
	g.AddEdge(&basetypes.Edge{From: "fn:C", To: "fn:D", Kind: basetypes.EdgeCalls, Tier: "ast"})

	subs, err := findPaths(g, "fn:A", "fn:D", WalkOptions{MaxDepth: 5, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}})
	require.NoError(t, err)
	assert.Len(t, subs, 2, "菱形依赖应找到2条路径")
	for _, sg := range subs {
		assert.Equal(t, "fn:A", sg.Nodes[0].ID)
		assert.Equal(t, "fn:D", sg.Nodes[len(sg.Nodes)-1].ID)
		assert.Len(t, sg.Edges, 2, "每条路径应含2跳")
	}
}

// TestFindPaths_NoPath 验证无路径返回空。
func TestFindPaths_NoPath(t *testing.T) {
	g := newChainGraph(t)
	subs, err := findPaths(g, "fn:D", "fn:A", WalkOptions{MaxDepth: 3, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}})
	require.NoError(t, err)
	assert.Empty(t, subs, "D→A 在正向调用图上无路径")
}

// TestFindPaths_NotFound 验证起点/终点不存在返回错误。
func TestFindPaths_NotFound(t *testing.T) {
	g := newChainGraph(t)
	_, err := findPaths(g, "fn:不存在", "fn:D", WalkOptions{MaxDepth: 3})
	require.Error(t, err)
}

// TestEdgeKindAllowed 验证边类型过滤逻辑。
func TestEdgeKindAllowed(t *testing.T) {
	assert.True(t, edgeKindAllowed(basetypes.EdgeCalls, nil), "空集合应通过")
	assert.True(t, edgeKindAllowed(basetypes.EdgeCalls, []basetypes.EdgeKind{basetypes.EdgeCalls}))
	assert.False(t, edgeKindAllowed(basetypes.EdgeReads, []basetypes.EdgeKind{basetypes.EdgeCalls}))
}

// TestEngine_New 验证 Engine 构造与能力字段。
func TestEngine_New(t *testing.T) {
	g := graph_memory.New()
	e := New(g)
	assert.Equal(t, g, e.Store(), "Store() 应返回底层")
	// 内存版可能未实现可选接口，能力字段允许为 nil
	_ = e.SymbolSearcher()
	_ = e.PageRanker()
	_ = e.DeadCodeCandidator()
}

// TestEngine_Close 验证 Close 在无 io.Closer 时返回 nil。
func TestEngine_Close(t *testing.T) {
	g := graph_memory.New()
	e := New(g)
	assert.NoError(t, e.Close(), "内存版无 io.Closer 应返回 nil")
}

// TestEngine_ResolveNodeID 验证名称解析顺序：ID → 限定名 → 精确名 → 子串。
func TestEngine_ResolveNodeID(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "fn:foo", Kind: basetypes.KindFunction, Name: "foo", QualName: "pkg.foo", Language: "go"})
	e := New(g)
	for _, q := range []string{"fn:foo", "pkg.foo", "foo"} {
		id, err := e.resolveNodeID(q)
		require.NoError(t, err, "解析 %q 应成功", q)
		assert.Equal(t, "fn:foo", id)
	}
	_, err := e.resolveNodeID("")
	assert.Error(t, err, "空符号应报错")
}

// TestResolveNodeID_PackageFuncOnlyMatchesStub 验证 package.Func 形式
// 只匹配存根节点（外部包），不匹配项目内同名函数——避免误报。
//
// 场景：项目内有个名为 Command 的普通函数，同时 stdlib 有 exec.Command 存根。
// 查询 "exec.Command" 应只关联到 stdlib 存根，不关联到项目内 Command。
func TestResolveNodeID_PackageFuncOnlyMatchesStub(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "vuln\\main.go::Command", Kind: basetypes.KindFunction, Name: "Command", QualName: "vuln.Command", Language: "go"})
	g.AddNode(&basetypes.Node{ID: stubOSExecCommand, Kind: basetypes.KindFunction, Name: "Command", QualName: "os/exec.Command", Language: "go", Source: basetypes.SourceStd})
	e := New(g)

	// package.Func 形式查询：只应匹配存根节点（外部包），不匹配项目内 Command
	id, err := e.resolveNodeID("exec.Command")
	require.NoError(t, err, "exec.Command 应解析到存根节点")
	assert.Equal(t, "os/exec", basetypes.ParseUnifiedNodeID(id).PkgName, "??? stdlib ????????? Command")
	assert.Equal(t, stubOSExecCommand, id, "应匹配 os/exec::Command 存根")

	// 精确名查询 "Command" 本身多义（两个节点都叫 Command），
	// 可能返回任一——这是名称关联的固有特性，由调用方按 Tier/MinTier 复核。
	// 核心保证是：package.Func 形式不会把项目内 Command 误当外部包函数关联。
	id, _ = e.resolveNodeID("Command")
	assert.NotEmpty(t, id, "精确名查询应能找到某个 Command 节点")
}

// TestEngine_ResolveStub_Exact 验证结构化全路径精确匹配存根——方案B 的核心消歧能力。
//
// 场景：图中同时存在项目内 Command、stdlib os/exec::Command、stdlib net/http::Get。
// ResolveStub 用完整导入路径+符号名做 StubRest 精确等值，定到位唯一存根，
// 不受项目内同名函数干扰，也不在多个同名存根间随机取首。
func TestEngine_ResolveStub_Exact(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "vuln\\main.go::Command", Kind: basetypes.KindFunction, Name: "Command", QualName: "vuln.Command", Language: "go"})
	g.AddNode(&basetypes.Node{ID: stubOSExecCommand, Kind: basetypes.KindFunction, Name: "Command", QualName: "os/exec.Command", Language: "go", Source: basetypes.SourceStd})
	g.AddNode(&basetypes.Node{ID: stubNetHTTPGet, Kind: basetypes.KindFunction, Name: "Get", QualName: "net/http.Get", Language: "go", Source: basetypes.SourceStd})
	e := New(g)

	id, err := e.ResolveStub("os/exec", "Command")
	require.NoError(t, err)
	assert.Equal(t, stubOSExecCommand, id, "全路径精确匹配应定位 os/exec::Command")

	id, err = e.ResolveStub("net/http", "Get")
	require.NoError(t, err)
	assert.Equal(t, stubNetHTTPGet, id)

	// 路径与符号交叉错配：os/exec 下无 Get → 找不到
	_, err = e.ResolveStub("os/exec", "Get")
	assert.Error(t, err, "os/exec 包无 Get 符号应返回 Not Found")

	// 项目内 Command 非 stub，ResolveStub 不会关联（即便给 vuln 路径）
	_, err = e.ResolveStub("vuln", "Command")
	assert.Error(t, err, "项目内非存根节点不应被 ResolveStub 命中")

	// 空入参
	_, err = e.ResolveStub("", "Command")
	assert.Error(t, err, "空包路径应报错")
	_, err = e.ResolveStub("os/exec", "")
	assert.Error(t, err, "空符号应报错")
}

// TestEngine_ResolveStubByAlias 验证短别名后缀匹配（字符串入口的降级匹配）。
//
// 用户用导入别名形式查询 "exec.Command"（exec 是别名，存根 ID 用完整路径 os/exec）。
// 无法做 StubRest 精确等值，改用后缀匹配：StubRest 以 "exec::Command" 结尾。
func TestEngine_ResolveStubByAlias(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: stubOSExecCommand, Kind: basetypes.KindFunction, Name: "Command", QualName: "os/exec.Command", Language: "go", Source: basetypes.SourceStd})
	g.AddNode(&basetypes.Node{ID: stubFmtPrintln, Kind: basetypes.KindFunction, Name: "Println", QualName: "fmt.Println", Language: "go", Source: basetypes.SourceStd})
	g.AddNode(&basetypes.Node{ID: "vuln\\main.go::Command", Kind: basetypes.KindFunction, Name: "Command", QualName: "vuln.Command", Language: "go"})
	e := New(g)

	id, err := e.resolveStubByAlias("exec", "Command")
	require.NoError(t, err)
	assert.Equal(t, stubOSExecCommand, id, "别名后缀应命中 os/exec::Command 而非项目内 Command")

	id, err = e.resolveStubByAlias("fmt", "Println")
	require.NoError(t, err)
	assert.Equal(t, stubFmtPrintln, id)

	// 别名与符号错配：exec 下无 Println
	_, err = e.resolveStubByAlias("exec", "Println")
	assert.Error(t, err)

	// 空入参
	_, err = e.resolveStubByAlias("", "Command")
	assert.Error(t, err)
}

// TestResolveNodeID_PackageFuncDisambiguatesStubs 验证 resolveNodeID 的 package.Func
// 形式在多个同名存根并存时仍只返回存根（不返回项目内同名函数）。
//
// 场景：os/exec::Command 与 other/pkg::Command 两个同名存根 + 项目内 Command。
// "exec.Command" 经后缀匹配命中 os/exec::Command（StubRest 以 "exec::Command" 结尾）。
// 注意：短别名后缀对 os/exec vs a/exec 同尾缀仍多义，欲彻底消歧须用 ResolveStub 全路径。
func TestResolveNodeID_PackageFuncDisambiguatesStubs(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "vuln\\main.go::Command", Kind: basetypes.KindFunction, Name: "Command", QualName: "vuln.Command", Language: "go"})
	g.AddNode(&basetypes.Node{ID: stubOSExecCommand, Kind: basetypes.KindFunction, Name: "Command", QualName: "os/exec.Command", Language: "go", Source: basetypes.SourceStd})
	g.AddNode(&basetypes.Node{ID: stubOtherPkgCommand, Kind: basetypes.KindFunction, Name: "Command", QualName: "other/pkg.Command", Language: "go", Source: basetypes.SourceDep})
	e := New(g)

	id, err := e.resolveNodeID("exec.Command")
	require.NoError(t, err)
	assert.Equal(t, "os/exec", basetypes.ParseUnifiedNodeID(id).PkgName, "package.Func ??????????????? Command")
	assert.Equal(t, stubOSExecCommand, id, "后缀 exec::Command 应命中 os/exec 而非 other/pkg")
}

// TestStubNodeSourceStructuredFieldWins 验证结构化 Source 不受冲突 Meta 影响。
func TestStubNodeSourceStructuredFieldWins(t *testing.T) {
	tests := []struct {
		name string
		node *basetypes.Node
		want string
	}{
		{name: "structured external overrides local meta", node: &basetypes.Node{Source: basetypes.SourceDep, Meta: map[string]any{basetypes.MetaSource: basetypes.SourceLocal}}, want: basetypes.SourceDep},
		{name: "structured local overrides external meta", node: &basetypes.Node{Source: basetypes.SourceLocal, Meta: map[string]any{basetypes.MetaSource: basetypes.SourceStd, basetypes.MetaIsExternal: true}}, want: basetypes.SourceLocal},
		{name: "missing structured source ignores external meta", node: &basetypes.Node{Meta: map[string]any{basetypes.MetaSource: basetypes.SourceStd, basetypes.MetaIsExternal: true}}, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, stubNodeSource(tt.node))
		})
	}
}
