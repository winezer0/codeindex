package passes

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestResolveMethodCallRebind_CollapsesCrossFileMethods 验证跨文件方法接收者重定向：
// 当同类型的多个方法分散在不同文件时，EdgeMemberOf 指向 <methodfile>::Type 的幽灵目标，
// 该 pass 必须将其统一重写为 <typefile>::Type 的规范目标，确保 InferImplements 和下游工具可见完整方法集。
func TestResolveMethodCallRebind_CollapsesCrossFileMethods(t *testing.T) {
	g := graph_memory.New()

	// Type defined in indexer.go.
	typeID := "internal/indexer/indexer.go::Indexer"
	g.AddNode(&basetypes.Node{
		ID: typeID, Kind: basetypes.KindType, Name: "Indexer",
		FilePath: "internal/indexer/indexer.go", Language: "go",
	})

	// Method declared in a *different* file in the same package — the
	// parser emits a phantom receiver target.
	methodID := "internal/indexer/crash_isolation.go::Indexer.crashIsolationEnabled"
	g.AddNode(&basetypes.Node{
		ID: methodID, Kind: basetypes.KindMethod, Name: "crashIsolationEnabled",
		FilePath: "internal/indexer/crash_isolation.go", Language: "go",
	})
	phantomTarget := "internal/indexer/crash_isolation.go::Indexer"
	memberEdge := &basetypes.Edge{
		From: methodID, To: phantomTarget, Kind: basetypes.EdgeMemberOf,
		SourceFile: "internal/indexer/crash_isolation.go", Line: 23,
	}
	g.AddEdge(memberEdge)

	// Sanity: pre-pass the phantom target has no real node.
	require.Nil(t, g.GetNode(phantomTarget), "phantom target must not exist as a real node")

	count := ResolveMethodCallRebind(g)
	assert.Equal(t, 1, count,
		"cross-file method edge must be rebinded, returning 1 modified")

	// Post-pass: the edge points at the canonical type node.
	assert.Equal(t, typeID, memberEdge.To,
		"EdgeMemberOf must be rewritten from <methodfile>::Type to canonical <typefile>::Type")

	// And the same-file method on the type works too — covered by not
	// breaking a control case:
	g2 := graph_memory.New()
	g2.AddNode(&basetypes.Node{
		ID: "pkg/foo.go::Foo", Kind: basetypes.KindType, Name: "Foo",
		FilePath: "pkg/foo.go", Language: "go",
	})
	g2.AddNode(&basetypes.Node{
		ID: "pkg/foo.go::Foo.Bar", Kind: basetypes.KindMethod, Name: "Bar",
		FilePath: "pkg/foo.go", Language: "go",
	})
	sameFileEdge := &basetypes.Edge{
		From: "pkg/foo.go::Foo.Bar", To: "pkg/foo.go::Foo",
		Kind: basetypes.EdgeMemberOf, SourceFile: "pkg/foo.go", Line: 5,
	}
	g2.AddEdge(sameFileEdge)

	count2 := ResolveMethodCallRebind(g2)
	assert.Equal(t, 0, count2,
		"same-file method edge must return 0 modified")
	assert.Equal(t, "pkg/foo.go::Foo", sameFileEdge.To,
		"same-file method edge must be left unchanged")
}

// TestResolveMethodCallRebind_LanguageGated 验证语言门控：
// Java/TS/Python 的方法都定义在类体内，EdgeMemberOf 目标已是文件中真实存在，
// 该 pass 不得触碰非 Go 方法的接收者边。
func TestResolveMethodCallRebind_LanguageGated(t *testing.T) {
	g := graph_memory.New()

	// A type and a method in the same Go package — would normally be
	// a rebind candidate.
	g.AddNode(&basetypes.Node{
		ID: "pkg/types.go::Server", Kind: basetypes.KindType, Name: "Server",
		FilePath: "pkg/types.go", Language: "go",
	})
	// But the METHOD is declared as TypeScript (e.g. a TS extractor
	// that emits the same EdgeMemberOf shape for some bridging
	// reason). Pass must leave it alone.
	tsMethod := &basetypes.Node{
		ID: "pkg/handler.ts::Server.serve", Kind: basetypes.KindMethod, Name: "serve",
		FilePath: "pkg/handler.ts", Language: "typescript",
	}
	g.AddNode(tsMethod)
	edge := &basetypes.Edge{
		From: tsMethod.ID, To: "pkg/handler.ts::Server",
		Kind: basetypes.EdgeMemberOf, SourceFile: "pkg/handler.ts", Line: 1,
	}
	g.AddEdge(edge)

	count := ResolveMethodCallRebind(g)
	assert.Equal(t, 0, count,
		"non-Go method edge must return 0 modified")
	assert.Equal(t, "pkg/handler.ts::Server", edge.To,
		"non-Go method edge must NOT be rewritten by the Go-only rebind pass")
}

// TestResolveMethodCallRebind_AmbiguousNameSkipped 验证歧义名退避：
// 同包内存在两个不同 ID 的同名类型（Go 中不应出现，但做防御），pass 不应
// 随意选择，而应保持幽灵目标不动。
func TestResolveMethodCallRebind_AmbiguousNameSkipped(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{
		ID: "pkg/a.go::Dup", Kind: basetypes.KindType, Name: "Dup",
		FilePath: "pkg/a.go", Language: "go",
	})
	g.AddNode(&basetypes.Node{
		ID: "pkg/b.go::Dup", Kind: basetypes.KindType, Name: "Dup",
		FilePath: "pkg/b.go", Language: "go",
	})
	g.AddNode(&basetypes.Node{
		ID: "pkg/c.go::Dup.M", Kind: basetypes.KindMethod, Name: "M",
		FilePath: "pkg/c.go", Language: "go",
	})
	edge := &basetypes.Edge{
		From: "pkg/c.go::Dup.M", To: "pkg/c.go::Dup",
		Kind: basetypes.EdgeMemberOf, SourceFile: "pkg/c.go", Line: 1,
	}
	g.AddEdge(edge)

	count := ResolveMethodCallRebind(g)
	assert.Equal(t, 0, count,
		"ambiguous name must return 0 modified")
	assert.Equal(t, "pkg/c.go::Dup", edge.To,
		"ambiguous type name in same package must leave the edge phantom rather than guess")
}

// TestResolveMethodCallRebindPass_ImplementsResolver 验证包级变量实现 core.Resolver 接口且名称正确。
func TestResolveMethodCallRebindPass_ImplementsResolver(t *testing.T) {
	assert.Equal(t, "rebind-go-method-receivers", ResolveMethodCallRebindPass.Name(),
		"ResolveMethodCallRebindPass must report name 'rebind-go-method-receivers'")

	// 验证 Run 方法可正常调用且返回 int。
	g := graph_memory.New()
	n := ResolveMethodCallRebindPass.Run(g)
	assert.Equal(t, 0, n,
		"Run on empty graph must return 0")
}
