package query

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/audit"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// newInspectorAdapter 构造审计检查测试图：
//   - fn:Dead 入度0（死代码/入口）
//   - fn:Hot 被3个函数调用（热点）
//   - fn:Orphan 入度+出度均0（孤立）
//   - fn:A → unresolved::missing (未解析目标)
func newInspectorAdapter(t *testing.T) *AuditAdapter {
	t.Helper()
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "fn:Dead", Kind: basetypes.KindFunction, Name: "Dead", QualName: "pkg.Dead", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "fn:Hot", Kind: basetypes.KindFunction, Name: "Hot", QualName: "pkg.Hot", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "fn:Orphan", Kind: basetypes.KindFunction, Name: "Orphan", QualName: "pkg.Orphan", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "fn:A", Kind: basetypes.KindFunction, Name: "A", QualName: "pkg.A", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "missing", Kind: basetypes.KindFunction, Name: "missing", QualName: "pkg.missing", Language: "go", Stub: true})
	for _, caller := range []string{"fn:C1", "fn:C2", "fn:C3"} {
		g.AddNode(&basetypes.Node{ID: caller, Kind: basetypes.KindFunction, Name: caller[3:], QualName: "pkg." + caller[3:], Language: "go"})
		g.AddEdge(&basetypes.Edge{From: caller, To: "fn:Hot", Kind: basetypes.EdgeCalls, Tier: "ast"})
	}
	g.AddEdge(&basetypes.Edge{From: "fn:A", To: "unresolved::missing", Kind: basetypes.EdgeCalls, Tier: "heuristic", Origin: "ast_inferred"})
	return NewAuditAdapter(New(g))
}

// TestFindDeadCode 验证死代码：入度0的函数。
func TestFindDeadCode(t *testing.T) {
	a := newInspectorAdapter(t)
	dead, err := a.FindDeadCode(audit.FindOptions{})
	require.NoError(t, err)
	ids := nodeIDs(dead)
	assert.Contains(t, ids, "fn:Dead", "Dead 入度为0应被识别")
	assert.Contains(t, ids, "fn:Orphan", "Orphan 入度为0应被识别")
	assert.NotContains(t, ids, "fn:Hot", "Hot 有入度不应为死代码")
}

// TestFindHotspots 验证热点：按入度排序。
func TestFindHotspots(t *testing.T) {
	a := newInspectorAdapter(t)
	hot, err := a.FindHotspots(3, audit.FindOptions{})
	require.NoError(t, err)
	require.NotEmpty(t, hot)
	assert.Equal(t, "fn:Hot", hot[0].ID, "Hot 入度3应排首位")
}

// TestFindEntryPoints 验证入口点（入度0集合，语义=预期不被调用）。
func TestFindEntryPoints(t *testing.T) {
	a := newInspectorAdapter(t)
	eps, err := a.FindEntryPoints(audit.FindOptions{})
	require.NoError(t, err)
	ids := nodeIDs(eps)
	assert.Contains(t, ids, "fn:Dead")
}

// TestFindOrphanNodes 验证孤立节点：入度+出度均0。
func TestFindOrphanNodes(t *testing.T) {
	a := newInspectorAdapter(t)
	orphans, err := a.FindOrphanNodes(audit.FindOptions{})
	require.NoError(t, err)
	ids := nodeIDs(orphans)
	assert.Contains(t, ids, "fn:Orphan")
	assert.Contains(t, ids, "fn:Dead", "Dead 入度出度均0应算孤立")
	assert.NotContains(t, ids, "fn:A", "A 有出边到 unresolved 不算孤立")
}

// TestFindUnresolvedTargets 验证未解析目标边关联节点。
func TestFindUnresolvedTargets(t *testing.T) {
	a := newInspectorAdapter(t)
	uns, err := a.FindUnresolvedTargets(audit.FindOptions{})
	require.NoError(t, err)
	ids := nodeIDs(uns)
	assert.Contains(t, ids, "missing", "应提取 unresolved:: 后的 ID")
}

// TestConnectivityReport_Full 验证连通性报告完整性。
func TestConnectivityReport_Full(t *testing.T) {
	a := newInspectorAdapter(t)
	r, err := a.ConnectivityReport()
	require.NoError(t, err)
	assert.Equal(t, 8, r.TotalNodes, "应有8个节点(Dead/Hot/Orphan/A/missing/C1/C2/C3)")
	assert.Greater(t, r.TotalEdges, 0)
	assert.Contains(t, r.UnresolvedByKind, "calls", "应统计未解析边按类型")
}

// TestFindHotspots_WorkspaceFilter 验证 workspace 过滤。
func TestFindHotspots_WorkspaceFilter(t *testing.T) {
	a := newInspectorAdapter(t)
	hot, err := a.FindHotspots(10, audit.FindOptions{WorkspaceID: "no-such-ws"})
	require.NoError(t, err)
	assert.Empty(t, hot, "不存在的 workspace 应返回空")
}

// TestMatchCallFlows_Batch 验证批量规则执行。
func TestMatchCallFlows_Batch(t *testing.T) {
	a := newInspectorAdapter(t)
	rules := []audit.CallFlowRule{
		{Name: "r1", Seed: "fn:C1", Direction: "forward", Target: "fn:Hot", MaxDepth: 3},
		{Name: "r2", Seed: "fn:Dead", Direction: "forward", Target: "fn:Hot", MaxDepth: 3},
	}
	report, err := a.MatchCallFlows(rules)
	require.NoError(t, err)
	require.Len(t, report.Results, 2)
	assert.True(t, report.Results[0].Hit, "C1→Hot 应命中")
	assert.False(t, report.Results[1].Hit, "Dead→Hot 不应命中")
	assert.NotEmpty(t, report.Findings, "应产出审计发现")
}
