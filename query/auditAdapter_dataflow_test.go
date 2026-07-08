package query

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/audit"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// newDataFlowAdapter 构造数据流测试图：
//
//	source(var) --value_flow--> mid(fn) --arg_of--> sink(fn)
//	caller(fn) --returns_to--> retVar(var)
//	fn:R --reads--> var:Data
//	fn:W --writes--> var:Data
func newDataFlowAdapter(t *testing.T) *AuditAdapter {
	t.Helper()
	g := graph_memory.New()
	nodes := map[string]*basetypes.Node{
		"var:source": {ID: "var:source", Kind: basetypes.KindVariable, Name: "source", QualName: "pkg.source", Language: "go"},
		"fn:mid":     {ID: "fn:mid", Kind: basetypes.KindFunction, Name: "mid", QualName: "pkg.mid", Language: "go"},
		"fn:sink":    {ID: "fn:sink", Kind: basetypes.KindFunction, Name: "sink", QualName: "pkg.sink", Language: "go"},
		"fn:caller":  {ID: "fn:caller", Kind: basetypes.KindFunction, Name: "caller", QualName: "pkg.caller", Language: "go"},
		"var:ret":    {ID: "var:ret", Kind: basetypes.KindVariable, Name: "ret", QualName: "pkg.ret", Language: "go"},
		"var:Data":   {ID: "var:Data", Kind: basetypes.KindVariable, Name: "Data", QualName: "pkg.Data", Language: "go"},
		"fn:R":       {ID: "fn:R", Kind: basetypes.KindFunction, Name: "R", QualName: "pkg.R", Language: "go"},
		"fn:W":       {ID: "fn:W", Kind: basetypes.KindFunction, Name: "W", QualName: "pkg.W", Language: "go"},
	}
	for _, n := range nodes {
		g.AddNode(n)
	}
	g.AddEdge(&basetypes.Edge{From: "var:source", To: "fn:mid", Kind: basetypes.EdgeValueFlow, Tier: "ast", Origin: "ast_resolved"})
	g.AddEdge(&basetypes.Edge{From: "fn:mid", To: "fn:sink", Kind: basetypes.EdgeArgOf, Tier: "ast", Origin: "ast_resolved"})
	g.AddEdge(&basetypes.Edge{From: "fn:caller", To: "var:ret", Kind: basetypes.EdgeReturnsTo, Tier: "lsp", Origin: "lsp_resolved"})
	g.AddEdge(&basetypes.Edge{From: "fn:R", To: "var:Data", Kind: basetypes.EdgeReads, Tier: "ast", Origin: "ast_resolved"})
	g.AddEdge(&basetypes.Edge{From: "fn:W", To: "var:Data", Kind: basetypes.EdgeWrites, Tier: "ast", Origin: "ast_resolved"})
	return NewAuditAdapter(New(g))
}

// TestFindArgFlow 验证实参数据流（EdgeArgOf 正向）。
func TestFindArgFlow(t *testing.T) {
	a := newDataFlowAdapter(t)
	paths, err := a.FindArgFlow("fn:mid", audit.FindOptions{MaxDepth: 1})
	require.NoError(t, err)
	require.Len(t, paths, 1)
	assert.NotEmpty(t, paths[0].Edges, "应返回 ArgOf 边")
	assert.Equal(t, "fn:sink", paths[0].Edges[0].To)
}

// TestFindReturnFlow 验证返回值数据流（EdgeReturnsTo 反向）。
func TestReturnFlow_Backward(t *testing.T) {
	a := newDataFlowAdapter(t)
	paths, err := a.FindReturnFlow("fn:caller", audit.FindOptions{MaxDepth: 1})
	require.NoError(t, err)
	require.Len(t, paths, 1)
	assert.NotEmpty(t, paths[0].Edges)
}

// TestFindReads 验证读取函数查询（EdgeReads 反向）。
func TestFindReads(t *testing.T) {
	a := newDataFlowAdapter(t)
	readers, err := a.FindReads("var:Data", audit.FindOptions{MaxDepth: 1})
	require.NoError(t, err)
	assert.Len(t, readers, 1)
	assert.Equal(t, "fn:R", readers[0].ID)
}

// TestFindWrites 验证写入函数查询（EdgeWrites 反向）。
func TestFindWrites(t *testing.T) {
	a := newDataFlowAdapter(t)
	writers, err := a.FindWrites("var:Data", audit.FindOptions{MaxDepth: 1})
	require.NoError(t, err)
	assert.Len(t, writers, 1)
	assert.Equal(t, "fn:W", writers[0].ID)
}

// TestFindTaintPath 验证污染链：source→mid→sink 跨函数桥接。
func TestFindTaintPath(t *testing.T) {
	a := newDataFlowAdapter(t)
	paths, err := a.FindTaintPath("var:source", "fn:sink", audit.FindOptions{MaxDepth: 10})
	require.NoError(t, err)
	require.Len(t, paths, 1, "应找到一条污染路径")
	assert.Equal(t, "var:source", paths[0].Nodes[0].ID)
	assert.Equal(t, "fn:sink", paths[0].Nodes[len(paths[0].Nodes)-1].ID)
	assert.Len(t, paths[0].Edges, 2, "路径应含2跳：value_flow + arg_of")
}

// TestFindTaintPath_NoPath 验证无路径返回空。
func TestFindTaintPath_NoPath(t *testing.T) {
	a := newDataFlowAdapter(t)
	paths, err := a.FindTaintPath("fn:R", "fn:sink", audit.FindOptions{MaxDepth: 5})
	require.NoError(t, err)
	assert.Empty(t, paths, "R 与 sink 无数据流连接，应无路径")
}

// TestFindFullDataContext 验证完整数据上下文汇总。
func TestFindFullDataContext(t *testing.T) {
	a := newDataFlowAdapter(t)
	edges, err := a.FindFullDataContext("fn:mid", audit.FindOptions{})
	require.NoError(t, err)
	kinds := map[string]bool{}
	for _, e := range edges {
		kinds[string(e.Kind)] = true
	}
	assert.True(t, kinds["value_flow"] || kinds["arg_of"], "应包含 ValueFlow 或 ArgOf 边")
}

// TestFindFullDataContext_TierFilter 验证 FullDataContext 的准确度过滤。
func TestFindFullDataContext_TierFilter(t *testing.T) {
	a := newDataFlowAdapter(t)
	all, _ := a.FindFullDataContext("fn:mid", audit.FindOptions{})
	precise, _ := a.FindFullDataContext("fn:mid", audit.FindOptions{MinTier: "lsp"})
	assert.LessOrEqual(t, len(precise), len(all), "MinTier=lsp 应过滤掉 ast 边")
}

// TestFindTaintPath_TierFilter 验证污染链的准确度过滤：MinTier=lsp 时 ast 边路径被剔除。
func TestFindTaintPath_TierFilter(t *testing.T) {
	a := newDataFlowAdapter(t)
	all, err := a.FindTaintPath("var:source", "fn:sink", audit.FindOptions{MaxDepth: 10})
	require.NoError(t, err)
	assert.Len(t, all, 1, "无 MinTier 应返回路径")
	precise, err := a.FindTaintPath("var:source", "fn:sink", audit.FindOptions{MaxDepth: 10, MinTier: "lsp"})
	require.NoError(t, err)
	assert.Empty(t, precise, "MinTier=lsp 应过滤掉含 ast 边的路径")
}
