package query

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/audit"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// newTestAdapter 构造带 3 节点调用链 A→B→C 的测试 adapter。
func newTestAdapter(t *testing.T) (*AuditAdapter, *graph_memory.Graph) {
	t.Helper()
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "fn:A", Kind: basetypes.KindFunction, Name: "A", QualName: "pkg.A", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "fn:B", Kind: basetypes.KindFunction, Name: "B", QualName: "pkg.B", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "fn:C", Kind: basetypes.KindFunction, Name: "C", QualName: "pkg.C", Language: "go"})
	g.AddEdge(&basetypes.Edge{From: "fn:A", To: "fn:B", Kind: basetypes.EdgeCalls, Tier: "ast", Origin: "ast_resolved"})
	g.AddEdge(&basetypes.Edge{From: "fn:B", To: "fn:C", Kind: basetypes.EdgeCalls, Tier: "ast", Origin: "ast_resolved"})
	e := New(g)
	return NewAuditAdapter(e), g
}

// TestAuditAdapter_InterfaceCompliance 运行时验证 adapter 实现 6 个 audit 接口。
func TestAuditAdapter_InterfaceCompliance(t *testing.T) {
	a, _ := newTestAdapter(t)
	assert.Implements(t, (*audit.Auditor)(nil), a)
	assert.Implements(t, (*audit.CallFlowAuditor)(nil), a)
	assert.Implements(t, (*audit.DataFlowAuditor)(nil), a)
	assert.Implements(t, (*audit.TypeHierarchyAuditor)(nil), a)
	assert.Implements(t, (*audit.AuditInspector)(nil), a)
	assert.Implements(t, (*audit.RuleDrivenAuditor)(nil), a)
}

// TestAuditAdapter_ResolveNode 验证名称解析（限定名 + 精确名 + ID）。
func TestAuditAdapter_ResolveNode(t *testing.T) {
	a, _ := newTestAdapter(t)
	for _, q := range []string{"pkg.A", "A", "fn:A"} {
		n, err := a.ResolveNode(q)
		require.NoError(t, err, "解析 %q 应成功", q)
		assert.Equal(t, "fn:A", n.ID)
	}
	_, err := a.ResolveNode("不存在的符号")
	assert.Error(t, err)
}

// TestAuditAdapter_ResolveNodes 验证模糊解析。
func TestAuditAdapter_ResolveNodes(t *testing.T) {
	a, _ := newTestAdapter(t)
	ns, err := a.ResolveNodes("B", 10)
	require.NoError(t, err)
	assert.NotEmpty(t, ns)
}

// TestAuditAdapter_FindCallees 验证正向调用查询 A→B。
func TestAuditAdapter_FindCallees(t *testing.T) {
	a, _ := newTestAdapter(t)
	callees, err := a.FindCallees("A", audit.FindOptions{MaxDepth: 1})
	require.NoError(t, err)
	assert.Len(t, callees, 1)
	assert.Equal(t, "fn:B", callees[0].ID)
}

// TestAuditAdapter_FindCallers 验证反向调用查询 C←B。
func TestAuditAdapter_FindCallers(t *testing.T) {
	a, _ := newTestAdapter(t)
	callers, err := a.FindCallers("C", audit.FindOptions{MaxDepth: 1})
	require.NoError(t, err)
	assert.Len(t, callers, 1)
	assert.Equal(t, "fn:B", callers[0].ID)
}

// TestAuditAdapter_FindCallChain 验证调用链路径 A→B→C。
func TestAuditAdapter_FindCallChain(t *testing.T) {
	a, _ := newTestAdapter(t)
	paths, err := a.FindCallChain("A", "C", audit.FindOptions{MaxDepth: 5})
	require.NoError(t, err)
	require.Len(t, paths, 1)
	assert.Len(t, paths[0].Nodes, 3)
	assert.Equal(t, "fn:A", paths[0].Nodes[0].ID)
	assert.Equal(t, "fn:C", paths[0].Nodes[2].ID)
	assert.Len(t, paths[0].Edges, 2)
}

// TestAuditAdapter_FindCallersByDepth 验证多层反向 A←B←C 的调用方树。
func TestAuditAdapter_FindCallersByDepth(t *testing.T) {
	a, _ := newTestAdapter(t)
	callers, err := a.FindCallersByDepth("C", 2, audit.FindOptions{})
	require.NoError(t, err)
	ids := nodeIDs(callers)
	assert.Contains(t, ids, "fn:B")
	assert.Contains(t, ids, "fn:A")
}

// TestAuditAdapter_TierFilter 验证准确度过滤：MinTier=ast 时 heuristic 边被剔除。
func TestAuditAdapter_TierFilter(t *testing.T) {
	a, g := newTestAdapter(t)
	g.AddNode(&basetypes.Node{ID: "fn:D", Kind: basetypes.KindFunction, Name: "D", QualName: "pkg.D", Language: "go"})
	g.AddEdge(&basetypes.Edge{From: "fn:A", To: "fn:D", Kind: basetypes.EdgeCalls, Tier: "heuristic", Origin: "ast_inferred"})
	all, err := a.FindCallees("A", audit.FindOptions{MaxDepth: 1})
	require.NoError(t, err)
	assert.Len(t, all, 2, "无 MinTier 应返回全部含 heuristic")
	precise, err := a.FindCallees("A", audit.FindOptions{MaxDepth: 1, MinTier: "ast"})
	require.NoError(t, err)
	assert.Len(t, precise, 1, "MinTier=ast 应过滤掉 heuristic 边")
	assert.Equal(t, "fn:B", precise[0].ID)
}

// TestAuditAdapter_ConnectivityReport 验证连通性统计。
func TestAuditAdapter_ConnectivityReport(t *testing.T) {
	a, _ := newTestAdapter(t)
	r, err := a.ConnectivityReport()
	require.NoError(t, err)
	assert.Equal(t, 3, r.TotalNodes)
	assert.Equal(t, 2, r.TotalEdges)
}

// TestAuditAdapter_MatchCallFlow 验证规则驱动审计命中。
func TestAuditAdapter_MatchCallFlow(t *testing.T) {
	a, _ := newTestAdapter(t)
	rule := audit.CallFlowRule{
		Name: "reach-A-to-C", Seed: "A", Direction: "forward",
		Target: "C", MaxDepth: 5,
	}
	res, err := a.MatchCallFlow(rule)
	require.NoError(t, err)
	assert.True(t, res.Hit)
	assert.NotNil(t, res.Path)
}

// TestAuditAdapter_MatchCallFlow_StructuredStub 验证结构化端点字段
// （SeedPackage/SeedSymbol、TargetPackage/TargetSymbol）经 ResolveStub 精确匹配存根，
// 不被项目内同名诱饵函数干扰——方案B 的端到端验证。
//
// 图：fn:Entry →calls→ stdlib::os/exec::Command（存根）；另有项目内 fn:Decoy
// （Name=Command，非存根）作为诱饵。结构化 Target=(os/exec,Command) 应只解析到存根。
func TestAuditAdapter_MatchCallFlow_StructuredStub(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "fn:Entry", Kind: basetypes.KindFunction, Name: "Entry", QualName: "vuln.Entry", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "fn:Decoy", Kind: basetypes.KindFunction, Name: "Command", QualName: "vuln.Command", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "stdlib::os/exec::Command", Kind: basetypes.KindFunction, Name: "Command", QualName: "os/exec.Command", Language: "go"})
	g.AddEdge(&basetypes.Edge{From: "fn:Entry", To: "stdlib::os/exec::Command", Kind: basetypes.EdgeCalls, Tier: "ast", Origin: "ast_resolved"})
	a := NewAuditAdapter(New(g))

	// forward：Seed=项目内 Entry（字符串），Target=结构化存根（os/exec,Command）
	fwd := audit.CallFlowRule{
		Name: "entry-to-exec", Seed: "Entry", Direction: "forward",
		Target: "os/exec.Command", TargetPackage: "os/exec", TargetSymbol: "Command",
		MaxDepth: 5,
	}
	res, err := a.MatchCallFlow(fwd)
	require.NoError(t, err)
	assert.True(t, res.Hit, "结构化 Target 应精确解析到 os/exec::Command 存根并命中路径")
	require.NotNil(t, res.Path)
	assert.Equal(t, "stdlib::os/exec::Command", res.Path.Nodes[len(res.Path.Nodes)-1].ID, "路径终点应为存根而非诱饵 fn:Decoy")

	// backward：Seed=结构化存根（os/exec,Command），Target=项目内 Entry（字符串）
	bwd := audit.CallFlowRule{
		Name: "exec-callers", Seed: "os/exec.Command",
		SeedPackage: "os/exec", SeedSymbol: "Command",
		Direction: "backward", Target: "Entry", MaxDepth: 5,
	}
	res, err = a.MatchCallFlow(bwd)
	require.NoError(t, err)
	assert.True(t, res.Hit, "结构化 Seed 应精确解析到存根，反向路径命中")
	require.NotNil(t, res.Path)
	assert.Equal(t, "fn:Entry", res.Path.Nodes[0].ID, "反向路径起点应为调用方 Entry")
	assert.Equal(t, "stdlib::os/exec::Command", res.Path.Nodes[len(res.Path.Nodes)-1].ID, "反向路径终点应为存根（危险 sink）而非诱饵 fn:Decoy")
}

func nodeIDs(ns []audit.AuditNode) []string {
	out := make([]string, 0, len(ns))
	for _, n := range ns {
		out = append(out, n.ID)
	}
	return out
}
