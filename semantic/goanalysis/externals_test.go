package goanalysis

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// stdlibCallerFixture 写入一个调用 fmt.Println（标准库顶层函数）并使用
// fmt.Stringer（标准库接口）的单包模块。用于驱动 externals attribution 测试。
func stdlibCallerFixture(t *testing.T, root string) {
	t.Helper()
	writeGoMod(t, root, "example.com/stdlib")
	writeFile(t, root, "main.go", `package main

import "fmt"

type Banner struct{}

func (b Banner) String() string { return "hi" }

func Greet() {
	fmt.Println("hello")
	var _ fmt.Stringer = Banner{}
}
`)
}

func TestExternals_AttributesStdlibCallToModuleNode(t *testing.T) {
	root := resolvedTempDir(t)
	stdlibCallerFixture(t, root)

	g := graph_memory.New()
	g.AddNode(&basetypes.Node{
		ID: "main.go::Greet", Kind: basetypes.KindFunction, Name: "Greet",
		FilePath: "main.go", StartLine: 9, EndLine: 12, Language: "go",
	})
	g.AddNode(&basetypes.Node{
		ID: "main.go::Banner", Kind: basetypes.KindType, Name: "Banner",
		FilePath: "main.go", StartLine: 5, EndLine: 5, Language: "go",
	})
	g.AddNode(&basetypes.Node{
		ID: "main.go::Banner.String", Kind: basetypes.KindMethod, Name: "String",
		FilePath: "main.go", StartLine: 7, EndLine: 7, Language: "go",
	})

	p := newTestProvider(t)
	_, err := p.Enrich(g, root)
	require.NoError(t, err)

	// fmt.Println 应落地为 ext::go:fmt::Println 节点。
	println := g.GetNode("ext::go:fmt::Println")
	require.NotNil(t, println, "expected synthetic node for fmt.Println")
	assert.Equal(t, basetypes.KindFunction, println.Kind)
	assert.Equal(t, "Println", println.Name)
	assert.Equal(t, "go", println.Language)
	require.NotNil(t, println.Meta)
	assert.True(t, println.Meta["is_external"].(bool))
	assert.Equal(t, "stdlib", println.Meta["module_kind"])
	assert.Equal(t, "fmt", println.Meta["import_path"])
	assert.Equal(t, "go-types", println.Meta["semantic_source"])
	sig, _ := println.Meta["signature"].(string)
	assert.Contains(t, sig, "Println")

	// 标准库模块节点仅物化一次。
	stdlib := g.GetNode("NODE::[module]::[stdlib]::[]::[0]::[0]::[PkgName:stdlib]::[Language:go]::[Source:ext]")
	require.NotNil(t, stdlib, "expected synthetic stdlib module node")
	assert.Equal(t, basetypes.KindModule, stdlib.Kind)
	assert.Equal(t, "stdlib", stdlib.Meta["module_kind"])

	// Greet → fmt.Println 通过 EdgeCalls 以 lsp_resolved 连接。
	var callEdge *basetypes.Edge
	for _, e := range g.GetOutEdges("main.go::Greet") {
		if e.To == "ext::go:fmt::Println" && e.Kind == basetypes.EdgeCalls {
			callEdge = e
			break
		}
	}
	require.NotNil(t, callEdge, "expected EdgeCalls Greet → ext::go:fmt::Println")
	assert.Equal(t, basetypes.OriginLSPResolved, callEdge.Origin)
	assert.Equal(t, "go-types", callEdge.Meta["semantic_source"])

	// 外部符号 → 模块，通过 EdgeDependsOnModule 连接。
	var modEdge *basetypes.Edge
	for _, e := range g.GetOutEdges("ext::go:fmt::Println") {
		if e.To == "NODE::[module]::[stdlib]::[]::[0]::[0]::[PkgName:stdlib]::[Language:go]::[Source:ext]" && e.Kind == basetypes.EdgeDependsOnModule {
			modEdge = e
			break
		}
	}
	require.NotNil(t, modEdge, "external symbol must link to its module via EdgeDependsOnModule")
	assert.Equal(t, basetypes.OriginLSPResolved, modEdge.Origin)

	// fmt.Stringer 应落地为 KindInterface 类型的外部节点。
	stringer := g.GetNode("ext::go:fmt::Stringer")
	require.NotNil(t, stringer, "expected synthetic node for fmt.Stringer")
	assert.Equal(t, basetypes.KindInterface, stringer.Kind)
}

func TestExternals_DepInModuleCacheGetsModuleNode(t *testing.T) {
	root := resolvedTempDir(t)
	t.Setenv("GOFLAGS", "-mod=mod")

	writeFile(t, root, "go.mod", `module example.com/depcaller

go 1.21

require golang.org/x/tools v0.20.0
`)
	writeFile(t, root, "main.go", `package main

import "golang.org/x/tools/go/packages"

func Use() *packages.Config {
	return &packages.Config{}
}
`)
	runGo(t, root, "mod", "download")

	g := graph_memory.New()
	g.AddNode(&basetypes.Node{
		ID: "main.go::Use", Kind: basetypes.KindFunction, Name: "Use",
		FilePath: "main.go", StartLine: 5, EndLine: 7, Language: "go",
	})

	p := newTestProvider(t)
	res, err := p.Enrich(g, root)
	require.NoError(t, err)
	require.NotNil(t, res)

	expectedModuleID := basetypes.MakeEcoModuleNodeID("go", "golang.org/x/tools", "v0.20.0")
	var foundModule *basetypes.Node
	for _, n := range g.AllNodes() {
		if n.Kind != basetypes.KindModule {
			continue
		}
		if n.ID == expectedModuleID {
			foundModule = n
			break
		}
	}
	require.NotNil(t, foundModule, "expected x/tools module node with module metadata")
	assert.Equal(t, "module_cache", foundModule.Meta["module_kind"])
	assert.Equal(t, "go", foundModule.Language)

	var edge *basetypes.Edge
	for _, e := range g.GetOutEdges("main.go::Use") {
		if strings.HasPrefix(e.To, "ext::go:golang.org/x/tools/go/packages::") {
			edge = e
			break
		}
	}
	require.NotNil(t, edge, "expected an edge from Use to a packages.* external node")
	assert.Equal(t, basetypes.OriginLSPResolved, edge.Origin)
}

func TestExternals_ClaimsResolverStubEdge(t *testing.T) {
	root := resolvedTempDir(t)
	stdlibCallerFixture(t, root)

	g := graph_memory.New()
	g.AddNode(&basetypes.Node{
		ID: "main.go::Greet", Kind: basetypes.KindFunction, Name: "Greet",
		FilePath: "main.go", StartLine: 9, EndLine: 12, Language: "go",
	})
	g.AddNode(&basetypes.Node{
		ID: "main.go::Banner", Kind: basetypes.KindType, Name: "Banner",
		FilePath: "main.go", StartLine: 5, EndLine: 5, Language: "go",
	})
	g.AddNode(&basetypes.Node{
		ID: "main.go::Banner.String", Kind: basetypes.KindMethod, Name: "String",
		FilePath: "main.go", StartLine: 7, EndLine: 7, Language: "go",
	})

	stubEdge := &basetypes.Edge{
		From: "main.go::Greet", To: basetypes.MakeToNodeBASE("go", "Println", "fmt").ToString(), Kind: basetypes.EdgeCalls,
		SourceFile: "main.go", Line: 10,
		Confidence: 0.0, ConfidenceLabel: "INFERRED",
		Origin: basetypes.OriginTextMatched,
	}
	g.AddEdge(stubEdge)

	p := newTestProvider(t)
	_, err := p.Enrich(g, root)
	require.NoError(t, err)

	// 原始 stub bucket 必须清空；新 bucket 应持有该边。
	stubTarget := basetypes.MakeToNodeBASE("go", "Println", "fmt").ToString()
	stubInBucket := false
	for _, e := range g.GetInEdges(stubTarget) {
		_ = e
		stubInBucket = true
	}
	assert.False(t, stubInBucket, "stub bucket must be empty after externals upgrade")

	var realEdge *basetypes.Edge
	for _, e := range g.GetOutEdges("main.go::Greet") {
		if e.To == "ext::go:fmt::Println" && e.Kind == basetypes.EdgeCalls {
			realEdge = e
			break
		}
	}
	require.NotNil(t, realEdge)
	assert.Equal(t, basetypes.OriginLSPResolved, realEdge.Origin, "claimed stub edges must be promoted to lsp_resolved")
	assert.Equal(t, 1.0, realEdge.Confidence)
	require.NotNil(t, realEdge.Meta)
	assert.Equal(t, "go-types", realEdge.Meta["semantic_source"])

	// stub edge 的同一指针必须指向真实节点。
	assert.Same(t, stubEdge, realEdge, "claim should mutate the existing edge struct, not duplicate it")
}

func TestExternals_ClaimsFuzzyStubByLineAndName(t *testing.T) {
	// 解析器对无法分类的外部接收者方法调用（如 os.Stdout.Write）
	// 会发出 UNRS::*.Method 格式的存根。模糊认领路径通过
	// (行号, 尾部名称) 匹配，确保存根不会与真实 ext::go: 节点共存。
	root := resolvedTempDir(t)
	writeGoMod(t, root, "example.com/methodcall")
	writeFile(t, root, "main.go", `package main

import "os"

func Write() {
	os.Stdout.Write([]byte("x"))
}
`)

	g := graph_memory.New()
	g.AddNode(&basetypes.Node{
		ID: "main.go::Write", Kind: basetypes.KindFunction, Name: "Write",
		FilePath: "main.go", StartLine: 5, EndLine: 7, Language: "go",
	})
	stubEdge := &basetypes.Edge{
		From: "main.go::Write", To: "UNRS::*.Write", Kind: basetypes.EdgeCalls,
		SourceFile: "main.go", Line: 6,
		Confidence: 0.0, ConfidenceLabel: "INFERRED",
		Origin: basetypes.OriginTextMatched,
	}
	g.AddEdge(stubEdge)

	p := newTestProvider(t)
	_, err := p.Enrich(g, root)
	require.NoError(t, err)

	// stub bucket 必须清空——模糊认领应已重写该边。
	stubInBucket := false
	for _, e := range g.GetInEdges("UNRS::*.Write") {
		_ = e
		stubInBucket = true
	}
	assert.False(t, stubInBucket, "fuzzy claim must drain the UNRS::*.Write bucket")

	// 真实 ext::go:os::File.Write 节点应持有该调用。
	realNode := g.GetNode("ext::go:os::File.Write")
	require.NotNil(t, realNode, "expected ext::go:os::File.Write to be created")
	assert.Equal(t, basetypes.KindMethod, realNode.Kind)
	assert.Equal(t, "File", realNode.Meta[basetypes.MetaReceiver])

	var realEdge *basetypes.Edge
	for _, e := range g.GetOutEdges("main.go::Write") {
		if e.To == "ext::go:os::File.Write" && e.Kind == basetypes.EdgeCalls {
			realEdge = e
			break
		}
	}
	require.NotNil(t, realEdge, "expected EdgeCalls Write → ext::go:os::File.Write")
	assert.Equal(t, basetypes.OriginLSPResolved, realEdge.Origin)
	assert.Same(t, stubEdge, realEdge, "fuzzy claim should mutate the existing edge struct")
}

func TestExternals_FuzzyClaimDoesNotMatchAcrossLines(t *testing.T) {
	// 保守性检查：如果 stub 边在不同行，模糊认领必须不匹配——
	// 否则会破坏同名但无关的出边。
	root := resolvedTempDir(t)
	stdlibCallerFixture(t, root)

	g := graph_memory.New()
	g.AddNode(&basetypes.Node{
		ID: "main.go::Greet", Kind: basetypes.KindFunction, Name: "Greet",
		FilePath: "main.go", StartLine: 9, EndLine: 12, Language: "go",
	})
	g.AddNode(&basetypes.Node{
		ID: "main.go::Banner", Kind: basetypes.KindType, Name: "Banner",
		FilePath: "main.go", StartLine: 5, EndLine: 5, Language: "go",
	})
	g.AddNode(&basetypes.Node{
		ID: "main.go::Banner.String", Kind: basetypes.KindMethod, Name: "String",
		FilePath: "main.go", StartLine: 7, EndLine: 7, Language: "go",
	})
	wrongLineStub := &basetypes.Edge{
		From: "main.go::Greet", To: "UNRS::*.Println", Kind: basetypes.EdgeCalls,
		SourceFile: "main.go", Line: 99,
	}
	g.AddEdge(wrongLineStub)

	p := newTestProvider(t)
	_, err := p.Enrich(g, root)
	require.NoError(t, err)

	stillThere := false
	for _, e := range g.GetInEdges("UNRS::*.Println") {
		_ = e
		stillThere = true
	}
	assert.True(t, stillThere, "fuzzy claim must not match across lines")
}

func TestExternals_SkipsBuiltinsAndUniverseScope(t *testing.T) {
	root := resolvedTempDir(t)
	writeGoMod(t, root, "example.com/builtins")
	writeFile(t, root, "main.go", `package main

func Loop(xs []int) int {
	n := 0
	for _, x := range xs {
		n += x
	}
	return len(xs) + n
}
`)

	g := graph_memory.New()
	g.AddNode(&basetypes.Node{
		ID: "main.go::Loop", Kind: basetypes.KindFunction, Name: "Loop",
		FilePath: "main.go", StartLine: 3, EndLine: 9, Language: "go",
	})

	p := newTestProvider(t)
	_, err := p.Enrich(g, root)
	require.NoError(t, err)

	for _, n := range g.AllNodes() {
		if n.Kind == basetypes.KindModule {
			continue
		}
		if !strings.HasPrefix(n.ID, "ext::") {
			continue
		}
		t.Fatalf("unexpected external node from universe-scope obj: %s", n.ID)
	}
}

func TestExternals_IdempotentOnReEnrich(t *testing.T) {
	root := resolvedTempDir(t)
	stdlibCallerFixture(t, root)

	g := graph_memory.New()
	g.AddNode(&basetypes.Node{
		ID: "main.go::Greet", Kind: basetypes.KindFunction, Name: "Greet",
		FilePath: "main.go", StartLine: 9, EndLine: 12, Language: "go",
	})
	g.AddNode(&basetypes.Node{
		ID: "main.go::Banner", Kind: basetypes.KindType, Name: "Banner",
		FilePath: "main.go", StartLine: 5, EndLine: 5, Language: "go",
	})
	g.AddNode(&basetypes.Node{
		ID: "main.go::Banner.String", Kind: basetypes.KindMethod, Name: "String",
		FilePath: "main.go", StartLine: 7, EndLine: 7, Language: "go",
	})

	p := newTestProvider(t)
	_, err := p.Enrich(g, root)
	require.NoError(t, err)
	_, err = p.Enrich(g, root)
	require.NoError(t, err)

	// 统计 Greet → fmt.Println 边。重复 Enrich 不得产生重复。
	matchingEdges := 0
	for _, e := range g.GetOutEdges("main.go::Greet") {
		if e.To == "ext::go:fmt::Println" && e.Kind == basetypes.EdgeCalls {
			matchingEdges++
		}
	}
	assert.Equal(t, 1, matchingEdges, "re-enrichment must not duplicate the external call edge")

	// 标准库模块节点仅一个。
	count := 0
	for _, n := range g.AllNodes() {
		if n.ID == "NODE::[module]::[stdlib]::[]::[0]::[0]::[PkgName:stdlib]::[Language:go]::[Source:ext]" {
			count++
		}
	}
	assert.Equal(t, 1, count)
}
