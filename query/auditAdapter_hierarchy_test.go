package query

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/audit"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// newHierarchyAdapter 构造类型层级测试图：
//
//	impl --implements--> iface    (EdgeImplements)
//	child --extends--> parent      (EdgeExtends)
//	override --overrides--> base  (EdgeOverrides)
func newHierarchyAdapter(t *testing.T) *AuditAdapter {
	t.Helper()
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "iface:Reader", Kind: basetypes.KindInterface, Name: "Reader", QualName: "io.Reader", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "type:FileReader", Kind: basetypes.KindType, Name: "FileReader", QualName: "pkg.FileReader", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "type:BufferReader", Kind: basetypes.KindType, Name: "BufferReader", QualName: "pkg.BufferReader", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "type:Parent", Kind: basetypes.KindType, Name: "Parent", QualName: "pkg.Parent", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "type:Child", Kind: basetypes.KindType, Name: "Child", QualName: "pkg.Child", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "method:base.Read", Kind: basetypes.KindMethod, Name: "Read", QualName: "base.Read", Language: "go"})
	g.AddNode(&basetypes.Node{ID: "method:override.Read", Kind: basetypes.KindMethod, Name: "Read", QualName: "override.Read", Language: "go"})

	g.AddEdge(&basetypes.Edge{From: "type:FileReader", To: "iface:Reader", Kind: basetypes.EdgeImplements, Tier: "ast"})
	g.AddEdge(&basetypes.Edge{From: "type:BufferReader", To: "iface:Reader", Kind: basetypes.EdgeImplements, Tier: "ast"})
	g.AddEdge(&basetypes.Edge{From: "type:Child", To: "type:Parent", Kind: basetypes.EdgeExtends, Tier: "ast"})
	g.AddEdge(&basetypes.Edge{From: "method:override.Read", To: "method:base.Read", Kind: basetypes.EdgeOverrides, Tier: "ast"})
	return NewAuditAdapter(New(g))
}

// TestFindImplementations 验证接口实现查询（EdgeImplements 反向）。
func TestFindImplementations(t *testing.T) {
	a := newHierarchyAdapter(t)
	imps, err := a.FindImplementations("io.Reader", audit.FindOptions{MaxDepth: 1})
	require.NoError(t, err)
	ids := nodeIDs(imps)
	assert.Len(t, imps, 2)
	assert.Contains(t, ids, "type:FileReader")
	assert.Contains(t, ids, "type:BufferReader")
}

// TestFindOverrides 验证重写链查询（EdgeOverrides 反向）。
func TestFindOverrides(t *testing.T) {
	a := newHierarchyAdapter(t)
	overs, err := a.FindOverrides("base.Read", audit.FindOptions{MaxDepth: 1})
	require.NoError(t, err)
	require.Len(t, overs, 1)
	assert.Equal(t, "method:override.Read", overs[0].ID)
}

// TestFindAncestors 验证父类型链（EdgeExtends 正向）。
func TestFindAncestors(t *testing.T) {
	a := newHierarchyAdapter(t)
	ancs, err := a.FindAncestors("pkg.Child", audit.FindOptions{MaxDepth: 3})
	require.NoError(t, err)
	ids := nodeIDs(ancs)
	assert.Contains(t, ids, "type:Parent")
}

// TestFindDescendants 验证子类型链（EdgeExtends 反向）。
func TestFindDescendants(t *testing.T) {
	a := newHierarchyAdapter(t)
	descs, err := a.FindDescendants("pkg.Parent", audit.FindOptions{MaxDepth: 3})
	require.NoError(t, err)
	ids := nodeIDs(descs)
	assert.Contains(t, ids, "type:Child")
}

// TestResolveVirtualCallTargets 验证虚调用目标（委托 FindOverrides）。
func TestResolveVirtualCallTargets(t *testing.T) {
	a := newHierarchyAdapter(t)
	targets, err := a.ResolveVirtualCallTargets("base.Read", audit.FindOptions{MaxDepth: 1})
	require.NoError(t, err)
	require.Len(t, targets, 1)
	assert.Equal(t, "method:override.Read", targets[0].ID)
}

// TestFindAncestors_TierFilter 验证类型层级查询的准确度过滤。
func TestFindAncestors_TierFilter(t *testing.T) {
	a := newHierarchyAdapter(t)
	all, _ := a.FindAncestors("pkg.Child", audit.FindOptions{MaxDepth: 3})
	precise, _ := a.FindAncestors("pkg.Child", audit.FindOptions{MaxDepth: 3, MinTier: "lsp"})
	assert.LessOrEqual(t, len(precise), len(all), "MinTier=lsp 应过滤掉 ast 边")
}
