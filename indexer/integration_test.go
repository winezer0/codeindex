package indexer_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery"
	querycompose "github.com/winezer0/codeindex/graph/graphquery/compose"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexCtx_BasicGoProject verifies the complete indexing pipeline for a basic Go project.
func TestIndexCtx_BasicGoProject(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping indexer integration fixture in short mode")
	}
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
	// Basic result validation
	assert.Equal(t, 2, res.FileCount, "should index 2 files")
	assert.Greater(t, res.NodeCount, 0, "should have nodes")
	assert.Greater(t, res.EdgeCount, 0, "should have edges")
	// Phase 1 verification: node output
	AssertNodeExists(t, g, "main", basetypes.KindFunction)
	AssertNodeExists(t, g, "Help", basetypes.KindFunction)
}
func TestIndexCtx_GoModuleDependencyUsesScopedCanonicalTarget(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping indexer integration fixture in short mode")
	}
	fixture := NewRepoFixture().
		AddFile("go.mod", `module example.com/test
go 1.21
require gopkg.in/yaml.v3 v3.0.1
`).
		AddFile("internal/embeds/embeds.go", `package embeds
import yaml "gopkg.in/yaml.v3"
var _ = yaml.Node{}
`)
	g, _, _ := IndexFixture(t, fixture, DefaultConfig())
	var module *basetypes.Node
	for _, node := range FindNodesByKind(g, basetypes.KindModule) {
		if node.PkgName == "gopkg.in/yaml.v3" && node.Version == "v3.0.1" {
			module = node
			break
		}
	}
	require.NotNil(t, module, "yaml.v3 module node must be materialized")
	require.NotEmpty(t, module.ScopeID, "module node must have a scope")
	require.True(t, basetypes.IsResolvedTarget(module.ID), "module node ID must be canonical")
	var moduleEdge *basetypes.Edge
	for _, edge := range FindEdgesByKind(g, basetypes.EdgeDependsOnModule) {
		if edge.To == module.ID {
			moduleEdge = edge
			break
		}
	}
	require.NotNil(t, moduleEdge, "yaml.v3 dependency must link to the scoped module node")
	nodes := graph_testutil.AllNodes(t, context.Background(), g)
	edges := graph_testutil.AllEdges(t, context.Background(), g)
	require.NoError(t, graph_store.ValidateFinalGraphSnapshot(nodes, edges))
}

// TestIndexCtx_CrossFileReference verifies cross-file reference resolution.
func TestIndexCtx_CrossFileReference(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping indexer integration fixture in short mode")
	}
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
	var call *basetypes.Edge
	for _, e := range graph_testutil.OutEdges(t, context.Background(), g, mainNodes[0].ID) {
		if e.Kind == basetypes.EdgeCalls {
			call = e
			break
		}
	}
	require.NotNil(t, call, "main call edge must be retained")
	assert.Equal(t, helperNodes[0].ID, call.To, "same-package cross-file call must resolve through the shared code unit")
	assert.Equal(t, basetypes.OriginASTResolved, call.Origin)
	assert.False(t, basetypes.IsExternalEdge(call))
}

// TestIndexCtx_PackageIndex verifies package name index construction and import resolution.
func TestIndexCtx_PackageIndex(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping indexer integration fixture in short mode")
	}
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
	// Phase 2: verify import edges point to file nodes
	importEdges := FindEdgesByKind(g, basetypes.EdgeImports)
	assert.GreaterOrEqual(t, len(importEdges), 1, "should have import edges")
}

// TestIndexCtx_ContractMatching verifies the contract pipeline runs without panic.
func TestIndexCtx_ContractMatching(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping indexer integration fixture in short mode")
	}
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
	provide := FindContractEdge(g, basetypes.EdgeProvides, provider.ID)
	require.NotNil(t, provide)
	require.NotNil(t, FindContractEdge(g, basetypes.EdgeConsumes, consumer.ID))
	require.NotNil(t, FindExactEdge(g, consumer.ID, provider.ID, basetypes.EdgeMatches))
	engine, err := querycompose.NewEngine(t.Context(), g)
	require.NoError(t, err)
	flow, err := engine.Traverse.QueryContext(t.Context(), graphquery.QueryRequest{
		Starts: []string{provider.ID}, Targets: []string{provide.From},
		Policy: querypolicy.Policy{Budget: querypolicy.Budget{MaxDepth: 1}, Profile: basetypes.FlowCall},
	})
	require.NoError(t, err)
	require.Len(t, flow.Paths, 1)
	require.Equal(t, basetypes.EdgeRouteToHandler, flow.Paths[0].Edges[0].Kind)
}

// FindContractEdge finds a local provide or consume edge pointing to the specified contract.
func FindContractEdge(g graph_store.Store, kind basetypes.EdgeKind, contractID string) *basetypes.Edge {
	for _, edge := range graph_testutil.AllEdgesNoT(context.Background(), g) {
		if edge != nil && edge.Kind == kind && edge.To == contractID {
			return edge
		}
	}
	return nil
}

// FindExactEdge finds an edge with exact match on both endpoints and kind.
func FindExactEdge(g graph_store.Store, from, to string, kind basetypes.EdgeKind) *basetypes.Edge {
	for _, edge := range graph_testutil.OutEdgesNoT(context.Background(), g, from) {
		if edge != nil && edge.To == to && edge.Kind == kind {
			return edge
		}
	}
	return nil
}

// TestIndexCtx_EmptyRepo verifies that an empty repository does not panic.
func TestIndexCtx_EmptyRepo(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping indexer integration fixture in short mode")
	}
	fixture := NewRepoFixture()
	g, _, res := IndexFixture(t, fixture, DefaultConfig())
	assert.Equal(t, 0, res.FileCount)
	assert.Equal(t, 0, res.NodeCount)
	assert.Equal(t, 0, res.EdgeCount)
	assert.Equal(t, 0, len(graph_testutil.AllNodes(t, context.Background(), g)))
}

// TestIndexCtx_SingleFile verifies indexing of a single-file project.
func TestIndexCtx_SingleFile(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping indexer integration fixture in short mode")
	}
	fixture := NewRepoFixture().
		AddFile("main.go", `package main
func main() { println("hello") }
`)
	g, _, res := IndexFixture(t, fixture, DefaultConfig())
	assert.Equal(t, 1, res.FileCount)
	AssertNodeExists(t, g, "main", basetypes.KindFunction)
}

// TestIndexCtx_MissingImport verifies that a missing import does not block indexing.
func TestIndexCtx_MissingImport(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping indexer integration fixture in short mode")
	}
	fixture := NewRepoFixture().
		AddFile("main.go", `package main
func main() {
	nonExistent.Call()
}
`)
	// Should not panic
	var res *indexer.IndexResult
	AssertNoPanic(t, func() {
		_, _, res = IndexFixture(t, fixture, DefaultConfig())
	})
	// Still indexes successfully
	assert.Equal(t, 1, res.FileCount)
}

// TestIndexCtx_TransformPipeline verifies the source code transform pipeline.
func TestIndexCtx_TransformPipeline(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping indexer integration fixture in short mode")
	}
	cfg := DefaultConfig()
	cfg.TransformRules = []indexer.TransformRule{
		{Name: "test-transform", Glob: "*.go", Command: []string{"cat"}},
	}
	fixture := NewRepoFixture().
		AddFile("main.go", `package main
func main() {}
`)
	g, _, _ := IndexFixture(t, fixture, cfg)
	// Should produce output normally after transform
	AssertNodeExists(t, g, "main", basetypes.KindFunction)
}
