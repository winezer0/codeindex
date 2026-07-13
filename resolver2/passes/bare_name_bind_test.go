package passes

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestBindBareNameScopeRefs_LocalWins 覆盖 headline 场景：函数声明了
// KindLocal `key1`；从该函数体出发指向 UNRS::key1 的 EdgeReads
// 应被改写为指向该 KindLocal 节点。
func TestBindBareNameScopeRefs_LocalWins(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::Handler"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "Handler", FilePath: "pkg/foo.go", Language: "go"})

	localID := owner + "#local:key1@+3"
	g.AddNode(&basetypes.Node{
		ID: localID, Kind: basetypes.KindLocal, Name: "key1",
		FilePath: "pkg/foo.go", StartLine: 3, EndLine: 3, Language: "go",
	})
	g.AddEdge(&basetypes.Edge{From: localID, To: owner, Kind: basetypes.EdgeMemberOf, SourceFile: "pkg/foo.go", Line: 3})

	edge := &basetypes.Edge{
		From: owner, To: "UNRS::key1",
		Kind: basetypes.EdgeReads, SourceFile: "pkg/foo.go", Line: 5,
	}
	g.AddEdge(edge)

	count := BindBareNameScopeRefs(g)

	assert.Equal(t, 1, count, "one edge must be rewritten")
	assert.Equal(t, localID, edge.To, "EdgeReads must be rewritten to the in-scope KindLocal")
}

// TestBindBareNameScopeRefs_FromBindingResolvesToOwner — 边的 From 本身是
// per-binding ID（`<func>#local:x@+N`）；pass 应去除后缀找到 enclosing function
// 并仍然正确绑定。
func TestBindBareNameScopeRefs_FromBindingResolvesToOwner(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::Handler"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "Handler", FilePath: "pkg/foo.go", Language: "go"})

	keyID := owner + "#local:key@+2"
	g.AddNode(&basetypes.Node{ID: keyID, Kind: basetypes.KindLocal, Name: "key", FilePath: "pkg/foo.go", StartLine: 2, Language: "go"})
	g.AddEdge(&basetypes.Edge{From: keyID, To: owner, Kind: basetypes.EdgeMemberOf})

	from := owner + "#local:out@+5"
	g.AddNode(&basetypes.Node{ID: from, Kind: basetypes.KindLocal, Name: "out", FilePath: "pkg/foo.go", StartLine: 5, Language: "go"})
	g.AddEdge(&basetypes.Edge{From: from, To: owner, Kind: basetypes.EdgeMemberOf})

	edge := &basetypes.Edge{From: from, To: "UNRS::key", Kind: basetypes.EdgeValueFlow, Line: 5}
	g.AddEdge(edge)

	count := BindBareNameScopeRefs(g)
	assert.Equal(t, 1, count, "one edge must be rewritten")
	assert.Equal(t, keyID, edge.To, "From with #local: suffix must still resolve via enclosing function")
}

// TestBindBareNameScopeRefs_ParamFallback 覆盖 Go 遮蔽回退：当没有 local 匹配时，
// 同名的 parameter 获胜。
func TestBindBareNameScopeRefs_ParamFallback(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::Handler"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "Handler", FilePath: "pkg/foo.go", Language: "go"})

	paramID := owner + "#param:req"
	g.AddNode(&basetypes.Node{ID: paramID, Kind: basetypes.KindParam, Name: "req", FilePath: "pkg/foo.go", Language: "go"})
	g.AddEdge(&basetypes.Edge{From: paramID, To: owner, Kind: basetypes.EdgeParamOf})

	edge := &basetypes.Edge{From: owner, To: "UNRS::req", Kind: basetypes.EdgeReads, Line: 3}
	g.AddEdge(edge)

	count := BindBareNameScopeRefs(g)
	assert.Equal(t, 1, count, "one edge must be rewritten")
	assert.Equal(t, paramID, edge.To, "no matching local — param with same name must take over")
}

// TestBindBareNameScopeRefs_LocalShadowsParam — param 和 local 同名；
// local 获胜（Go 遮蔽语义）。
func TestBindBareNameScopeRefs_LocalShadowsParam(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::Handler"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "Handler", FilePath: "pkg/foo.go", Language: "go"})

	paramID := owner + "#param:x"
	g.AddNode(&basetypes.Node{ID: paramID, Kind: basetypes.KindParam, Name: "x", FilePath: "pkg/foo.go", Language: "go"})
	g.AddEdge(&basetypes.Edge{From: paramID, To: owner, Kind: basetypes.EdgeParamOf})

	localID := owner + "#local:x@+4"
	g.AddNode(&basetypes.Node{ID: localID, Kind: basetypes.KindLocal, Name: "x", FilePath: "pkg/foo.go", StartLine: 4, Language: "go"})
	g.AddEdge(&basetypes.Edge{From: localID, To: owner, Kind: basetypes.EdgeMemberOf})

	edge := &basetypes.Edge{From: owner, To: "UNRS::x", Kind: basetypes.EdgeReads, Line: 6}
	g.AddEdge(edge)

	count := BindBareNameScopeRefs(g)
	assert.Equal(t, 1, count, "one edge must be rewritten")
	assert.Equal(t, localID, edge.To, "KindLocal must shadow KindParam with the same name")
}

// TestBindBareNameScopeRefs_RefBeforeDeclLeftAlone — 引用的行号在 local 的
// StartLine 之前，不可能绑定到该 local。pass 必须保持边未解析，不能反向查找。
func TestBindBareNameScopeRefs_RefBeforeDeclLeftAlone(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::Handler"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "Handler", FilePath: "pkg/foo.go", Language: "go"})

	localID := owner + "#local:tmp@+10"
	g.AddNode(&basetypes.Node{ID: localID, Kind: basetypes.KindLocal, Name: "tmp", FilePath: "pkg/foo.go", StartLine: 10, Language: "go"})
	g.AddEdge(&basetypes.Edge{From: localID, To: owner, Kind: basetypes.EdgeMemberOf})

	edge := &basetypes.Edge{From: owner, To: "UNRS::tmp", Kind: basetypes.EdgeReads, Line: 3}
	g.AddEdge(edge)

	count := BindBareNameScopeRefs(g)
	assert.Equal(t, 0, count, "no edge must be rewritten")
	assert.Equal(t, "UNRS::tmp", edge.To, "reference before declaration must not bind")
}

// TestBindBareNameScopeRefs_LatestShadowWins 覆盖标准 "last shadow in scope" 规则：
// 两个 local 跨作用域同名，声明行号更大（更靠近引用位置）的获胜。
func TestBindBareNameScopeRefs_LatestShadowWins(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::Handler"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "Handler", FilePath: "pkg/foo.go", Language: "go"})

	earlier := owner + "#local:err@+2"
	g.AddNode(&basetypes.Node{ID: earlier, Kind: basetypes.KindLocal, Name: "err", FilePath: "pkg/foo.go", StartLine: 2, Language: "go"})
	g.AddEdge(&basetypes.Edge{From: earlier, To: owner, Kind: basetypes.EdgeMemberOf})

	later := owner + "#local:err@+8"
	g.AddNode(&basetypes.Node{ID: later, Kind: basetypes.KindLocal, Name: "err", FilePath: "pkg/foo.go", StartLine: 8, Language: "go"})
	g.AddEdge(&basetypes.Edge{From: later, To: owner, Kind: basetypes.EdgeMemberOf})

	edge := &basetypes.Edge{From: owner, To: "UNRS::err", Kind: basetypes.EdgeReads, Line: 12}
	g.AddEdge(edge)

	count := BindBareNameScopeRefs(g)
	assert.Equal(t, 1, count, "one edge must be rewritten")
	assert.Equal(t, later, edge.To, "the most recent shadow before the reference line must win")
}

// TestBindBareNameScopeRefs_AmbiguousLeftAlone — 两个 local 同名且在同一行声明
//（合法 Go 中不应出现但防御性保留）：pass 必须保持边未解析，不能随便选一个。
func TestBindBareNameScopeRefs_AmbiguousLeftAlone(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::Handler"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "Handler", FilePath: "pkg/foo.go", Language: "go"})

	a := owner + "#local:err@+5"
	b := owner + "#local:err@+5#1"
	g.AddNode(&basetypes.Node{ID: a, Kind: basetypes.KindLocal, Name: "err", FilePath: "pkg/foo.go", StartLine: 5, Language: "go"})
	g.AddNode(&basetypes.Node{ID: b, Kind: basetypes.KindLocal, Name: "err", FilePath: "pkg/foo.go", StartLine: 5, Language: "go"})
	g.AddEdge(&basetypes.Edge{From: a, To: owner, Kind: basetypes.EdgeMemberOf})
	g.AddEdge(&basetypes.Edge{From: b, To: owner, Kind: basetypes.EdgeMemberOf})

	edge := &basetypes.Edge{From: owner, To: "UNRS::err", Kind: basetypes.EdgeReads, Line: 7}
	g.AddEdge(edge)

	count := BindBareNameScopeRefs(g)
	assert.Equal(t, 0, count, "no edge must be rewritten")
	assert.Equal(t, "UNRS::err", edge.To, "ambiguous candidates on same line must leave the edge unresolved")
}

// TestBindBareNameScopeRefs_QualifiedNotTouched 确保 pass 仅在裸名称上触发 —
// 限定形状（`*.Method`、`pkg.Name`、`UNRS::pyrel::...`）留给其他 pass。
func TestBindBareNameScopeRefs_QualifiedNotTouched(t *testing.T) {
	g := graph_memory.New()
	owner := "pkg/foo.go::Handler"
	g.AddNode(&basetypes.Node{ID: owner, Kind: basetypes.KindFunction, Name: "Handler", FilePath: "pkg/foo.go", Language: "go"})

	// 即使有 local 匹配非限定部分，限定形状也必须保持不变。
	g.AddNode(&basetypes.Node{ID: owner + "#local:Foo@+2", Kind: basetypes.KindLocal, Name: "Foo", FilePath: "pkg/foo.go", StartLine: 2, Language: "go"})
	g.AddEdge(&basetypes.Edge{From: owner + "#local:Foo@+2", To: owner, Kind: basetypes.EdgeMemberOf})

	keep := []*basetypes.Edge{
		{From: owner, To: "UNRS::*.Foo", Kind: basetypes.EdgeReads, Line: 5},
		{From: owner, To: "UNRS::pkg.Foo", Kind: basetypes.EdgeReads, Line: 6},
		{From: owner, To: "UNRS::pyrel::./foo", Kind: basetypes.EdgeReads, Line: 7},
	}
	for _, e := range keep {
		g.AddEdge(e)
	}

	count := BindBareNameScopeRefs(g)
	assert.Equal(t, 0, count, "no edge must be rewritten for qualified shapes")
	for _, e := range keep {
		assert.True(t,
			e.To == "UNRS::*.Foo" || e.To == "UNRS::pkg.Foo" || e.To == "UNRS::pyrel::./foo",
			"qualified shape %q must stay untouched", e.To,
		)
	}
}

// TestNewBareNameBindResolver 验证工厂函数返回正确的 core.Resolver 接口。
func TestNewBareNameBindResolver(t *testing.T) {
	r := NewBareNameBindResolver()
	assert.Equal(t, "bind-bare-name-scope-refs", r.Name())
	assert.NotNil(t, r)
}
