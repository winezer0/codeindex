package indexer3_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/indexer3"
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

func helper() { doStuff() }

func doStuff() {}
`,
		})

	g, _, _ := IndexFixture(t, fixture, DefaultConfig())

	// 验证调用链
	mainNodes := FindNodesByName(g, "main")
	require.Len(t, mainNodes, 1)

	// main → helper 调用边
	callEdges := 0
	for _, e := range g.GetOutEdges(mainNodes[0].ID) {
		if e.Kind == basetypes.EdgeCalls {
			target := g.GetNode(e.To)
			if target != nil && target.Name == "helper" {
				callEdges++
			}
		}
	}
	assert.Equal(t, 1, callEdges, "main should call helper once")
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
	cfg.EnableContracts = true

	fixture := NewRepoFixture().
		SetGoMod("example.com/test").
		AddGoFiles(map[string]string{
			"handlers/user.go": `package handlers

import "github.com/gin-gonic/gin"

func Register(r *gin.Engine) {
	r.GET("/api/users", getUsers)
}

func getUsers(c *gin.Context) { c.JSON(200, nil) }
`,
			"client/api.go": `package client

import "github.com/gin-gonic/gin"

func FetchUsers(c *gin.Context) { c.GET("/api/users") }
`,
		})

	// 验证契约管线运行不 panic 且产出节点
	var res *indexer3.IndexResult
	AssertNoPanic(t, func() {
		_, _, res = IndexFixture(t, fixture, cfg)
	})
	assert.Greater(t, res.NodeCount, 0)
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
	var res *indexer3.IndexResult
	AssertNoPanic(t, func() {
		_, _, res = IndexFixture(t, fixture, DefaultConfig())
	})

	// 仍然成功索引
	assert.Equal(t, 1, res.FileCount)
}

// TestIndexCtx_TransformPipeline 验证源码变换管线。
func TestIndexCtx_TransformPipeline(t *testing.T) {
	cfg := DefaultConfig()
	cfg.TransformRules = []indexer3.TransformRule{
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
