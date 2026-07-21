package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexCtx_BasicGoProject 验证基本 Go 项目的完整索引管线。
func TestIndexCtx_BasicGoProject(t *testing.T) {
	fixture := NewRepoFixture().
		SetGoMod("example.com/test").
		AddGoFiles(map[string]string{
			"main.go": `package main

import "example.com/test/internal/helper"

func main() {
	helper.Help()
}
`,
			"internal/helper/helper.go": `package helper

func Help() {}
`,
		})

	g, _, res := IndexFixture(t, fixture, DefaultConfig())

	// 基本结果验证
	assert.Equal(t, 2, res.FileCount, "should index 2 files")
	assert.Greater(t, res.NodeCount, 0, "should have nodes")
	assert.Greater(t, res.EdgeCount, 0, "should have edges")

	// Phase 1 验证：节点产出
	AssertNodeExists(t, g, "main", basetypes.KindFunction)
	AssertNodeExists(t, g, "Help", basetypes.KindFunction)
}

// TestIndexCtx_CrossFileReference 验证跨文件引用解析。
func TestIndexCtx_CrossFileReference(t *testing.T) {
	fixture := NewRepoFixture().
		SetGoMod("example.com/test").
		AddGoFiles(map[string]string{
			"main.go": `package main

func main() {
	helper()
}
`,
			"helper.go": `package main

func helper() {}
`,
		})

	g, _, _ := IndexFixture(t, fixture, DefaultConfig())

	mainNodes := FindNodesByName(g, "main")
	require.Len(t, mainNodes, 1)
	helperNodes := FindNodesByName(g, "helper")
	require.Len(t, helperNodes, 1)

	var resolvedCall *basetypes.Edge
	for _, e := range g.GetOutEdges(mainNodes[0].ID) {
		if e.Kind == basetypes.EdgeCalls && e.To == helperNodes[0].ID {
			resolvedCall = e
			break
		}
	}
	require.NotNil(t, resolvedCall, "main call must target the exact helper node ID")
	assert.Equal(t, basetypes.OriginASTResolved, resolvedCall.Origin)
	assert.False(t, basetypes.IsExternalSource(resolvedCall.Source))
}

// TestIndexCtx_PackageIndex 验证包名索引构建和 import 解析。
func TestIndexCtx_PackageIndex(t *testing.T) {
	fixture := NewRepoFixture().
		SetGoMod("example.com/myapp").
		AddGoFiles(map[string]string{
			"cmd/main.go": `package main

import "example.com/myapp/internal/auth"

func main() {
	auth.Authenticate()
}
`,
			"internal/auth/handler.go": `package auth

func Authenticate() {}
`,
			"internal/auth/middleware.go": `package auth

func Middleware() {}
`,
		})

	g, _, _ := IndexFixture(t, fixture, DefaultConfig())

	// Phase 2: 验证 import 边指向文件节点
	importEdges := FindEdgesByKind(g, basetypes.EdgeImports)
	assert.GreaterOrEqual(t, len(importEdges), 1, "should have import edges")
}

// TestIndexCtx_ContractMatching 验证契约管线运行不 panic。
func TestIndexCtx_ContractMatching(t *testing.T) {
	cfg := DefaultConfig()

	fixture := NewRepoFixture().
		SetGoMod("example.com/test").
		AddGoFiles(map[string]string{
			"handlers/user.go": `package handlers

import "net/http"

func Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/users", getUsers)
}

func getUsers(http.ResponseWriter, *http.Request) {}
`,
			"client/api.go": `package client

import "net/http"

func FetchUsers() { _, _ = http.Get("http://users/api/users") }
`,
		})

	g, _, res := IndexFixture(t, fixture, cfg)
	assert.Greater(t, res.NodeCount, 0)

	contracts := FindNodesByKind(g, basetypes.KindContract)
	require.Len(t, contracts, 2)
	roles := map[string]*basetypes.Node{}
	for _, contract := range contracts {
		role, _ := contract.Meta[basetypes.MetaRole].(string)
		roles[role] = contract
	}
	provider := roles["provider"]
	consumer := roles["consumer"]
	require.NotNil(t, provider)
	require.NotNil(t, consumer)
	require.NotNil(t, FindContractEdge(g, basetypes.EdgeProvides, provider.ID))
	require.NotNil(t, FindContractEdge(g, basetypes.EdgeConsumes, consumer.ID))
	require.NotNil(t, FindExactEdge(g, consumer.ID, provider.ID, basetypes.EdgeMatches))
}

// FindContractEdge 查找指向指定契约的本地提供或消费边。
func FindContractEdge(g graph_store.Store, kind basetypes.EdgeKind, contractID string) *basetypes.Edge {
	for _, edge := range g.AllEdges() {
		if edge != nil && edge.Kind == kind && edge.To == contractID {
			return edge
		}
	}
	return nil
}

// FindExactEdge 查找两端和类型完全匹配的边。
func FindExactEdge(g graph_store.Store, from, to string, kind basetypes.EdgeKind) *basetypes.Edge {
	for _, edge := range g.GetOutEdges(from) {
		if edge != nil && edge.To == to && edge.Kind == kind {
			return edge
		}
	}
	return nil
}

// TestIndexCtx_EmptyRepo 验证空仓库不 panic。
func TestIndexCtx_EmptyRepo(t *testing.T) {
	fixture := NewRepoFixture()

	g, _, res := IndexFixture(t, fixture, DefaultConfig())

	assert.Equal(t, 0, res.FileCount)
	assert.Equal(t, 0, res.NodeCount)
	assert.Equal(t, 0, res.EdgeCount)
	assert.Equal(t, 0, len(g.AllNodes()))
}

// TestIndexCtx_SingleFile 验证单文件项目。
func TestIndexCtx_SingleFile(t *testing.T) {
	fixture := NewRepoFixture().
		AddFile("main.go", `package main

func main() { println("hello") }
`)

	g, _, res := IndexFixture(t, fixture, DefaultConfig())

	assert.Equal(t, 1, res.FileCount)
	AssertNodeExists(t, g, "main", basetypes.KindFunction)
}

// TestIndexCtx_MissingImport 验证缺少 import 不阻塞索引。
func TestIndexCtx_MissingImport(t *testing.T) {
	fixture := NewRepoFixture().
		AddFile("main.go", `package main

func main() {
	nonExistent.Call()
}
`)

	// 不应 panic
	var res *indexer.IndexResult
	AssertNoPanic(t, func() {
		_, _, res = IndexFixture(t, fixture, DefaultConfig())
	})

	// 仍然成功索引
	assert.Equal(t, 1, res.FileCount)
}

// TestIndexCtx_TransformPipeline 验证源码变换管线。
func TestIndexCtx_TransformPipeline(t *testing.T) {
	cfg := DefaultConfig()
	cfg.TransformRules = []indexer.TransformRule{
		{Name: "test-transform", Glob: "*.go", Command: []string{"cat"}},
	}

	fixture := NewRepoFixture().
		AddFile("main.go", `package main

func main() {}
`)

	g, _, _ := IndexFixture(t, fixture, cfg)

	// 变换后应正常产出
	AssertNodeExists(t, g, "main", basetypes.KindFunction)
}
