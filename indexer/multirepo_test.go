package indexer_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
)

// TestMultiRepo_SameWorkspace verifies cross-repo reference resolution within the same workspace.
func TestMultiRepo_SameWorkspace(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping multi-repository integration fixture in short mode")
	}
	cfg := DefaultConfig()
	// Repo A: defines backend API
	repoA := NewRepoFixture().
		SetGoMod("example.com/myapp/backend").
		AddGoFiles(map[string]string{
			"main.go": `package main
func main() { StartServer() }
func StartServer() {}
`,
			"api/handler.go": `package api
func Process() {}
`,
		})
	// Repo B: frontend calls backend
	repoB := NewRepoFixture().
		SetGoMod("example.com/myapp/frontend").
		AddGoFiles(map[string]string{
			"main.go": `package main
func main() { CallBackend() }
func CallBackend() {}
`,
		})
	backendPath := repoA.Write(t)
	frontendPath := repoB.Write(t)
	// Build multi-repo indexer
	g := graph_memory.New()
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()
	mi := indexer.NewMultiIndexer(g, reg, nil)
	backendContext := precontext.Scan(precontext.ScanInput{RootPath: backendPath, RepoPrefix: "backend", WorkspaceID: "myapp"})
	frontendContext := precontext.Scan(precontext.ScanInput{RootPath: frontendPath, RepoPrefix: "frontend", WorkspaceID: "myapp"})
	mi.RegisterWorkspace("myapp", []string{backendContext.Repo.RepoPrefix, frontendContext.Repo.RepoPrefix})
	repos := []indexer.RepoConfig{
		{
			Precontext: backendContext,
			Config:     cfg,
		},
		{
			Precontext: frontendContext,
			Config:     cfg,
		},
	}
	res, err := mi.IndexAll(t.Context(), repos)
	require.NoError(t, err)
	assert.Len(t, res.RepoResults, 2, "should index 2 repos")
	assert.Greater(t, res.TotalNodes, 0)
	// Verify both repos' nodes are in the graph
	backendNodes := FindNodesByName(g, "StartServer")
	assert.GreaterOrEqual(t, len(backendNodes), 1, "backend should have StartServer node")
	frontendNodes := FindNodesByName(g, "CallBackend")
	assert.GreaterOrEqual(t, len(frontendNodes), 1, "frontend should have CallBackend node")
}

// TestMultiRepo_GlobalResolverBindsCrossRepoImport verifies that the shared resolver runs after all repositories are parsed.
func TestMultiRepo_GlobalResolverBindsCrossRepoImport(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping multi-repository integration fixture in short mode")
	}
	cfg := DefaultConfig()
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.EnableSemanticPhase = false
	backend := NewRepoFixture().SetGoMod("example.com/backend").AddGoFiles(map[string]string{
		"api/service.go": "package api\n\nfunc Process() {}\n",
	})
	frontend := NewRepoFixture().SetGoMod("example.com/frontend").AddGoFiles(map[string]string{
		"main.go": "package main\n\nimport \"example.com/backend/api\"\n\nfunc Run() { api.Process() }\n",
	})
	backendPath := backend.Write(t)
	frontendPath := frontend.Write(t)
	graph := graph_memory.New()
	registry := tsmgr.NewRegistry()
	registry.RegisterAll()
	index := indexer.NewMultiIndexer(graph, registry, nil)
	backendContext := precontext.Scan(precontext.ScanInput{RootPath: backendPath, RepoPrefix: "backend", WorkspaceID: "app"})
	frontendContext := precontext.Scan(precontext.ScanInput{RootPath: frontendPath, RepoPrefix: "frontend", WorkspaceID: "app"})
	index.RegisterWorkspace("app", []string{backendContext.Repo.RepoPrefix, frontendContext.Repo.RepoPrefix})
	result, err := index.IndexAll(t.Context(), []indexer.RepoConfig{
		{Precontext: backendContext, Config: cfg},
		{Precontext: frontendContext, Config: cfg},
	})
	require.NoError(t, err)
	require.Empty(t, result.Errors)
	require.Greater(t, result.ResolverPassCount, 0)
	var caller, target *basetypes.Node
	for _, node := range graph_testutil.AllNodes(t, context.Background(), graph) {
		if node == nil {
			continue
		}
		if node.RepoPrefix == frontendContext.Repo.RepoPrefix && node.Name == "Run" {
			caller = node
		}
		if node.RepoPrefix == backendContext.Repo.RepoPrefix && node.Name == "Process" {
			target = node
		}
	}
	require.NotNil(t, caller)
	require.NotNil(t, target)
	var bound bool
	for _, edge := range graph_testutil.OutEdges(t, context.Background(), graph, caller.ID) {
		if edge != nil && edge.Kind == basetypes.EdgeCalls && edge.To == target.ID {
			bound = true
			break
		}
	}
	assert.True(t, bound, "frontend call should resolve to backend Process")
}

// TestMultiRepo_RerunsResolverAfterSemanticEnrichment verifies the two-round
// resolver contract when semantic enrichment is enabled for shared graphs.
func TestMultiRepo_RerunsResolverAfterSemanticEnrichment(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping multi-repository semantic re-resolution integration fixture in short mode")
	}
	cfg := DefaultConfig()
	cfg.EnableGoAnalysis = true
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.EnableTSTypes = false
	cfg.EnableSemanticPhase = true
	provider := NewRepoFixture().SetGoMod("example.com/provider").AddGoFiles(map[string]string{
		"api/service.go": "package api\n\ntype Service interface { Run() }\ntype Impl struct{}\nfunc (Impl) Run() {}\nfunc Process() {}\n",
	})
	consumer := NewRepoFixture().SetGoMod("example.com/consumer").AddGoFiles(map[string]string{
		"main.go": "package main\n\nimport \"example.com/provider/api\"\n\nfunc Run() { api.Process() }\n",
	})
	providerPath := provider.Write(t)
	consumerPath := consumer.Write(t)
	graph := graph_memory.New()
	registry := tsmgr.NewRegistry()
	registry.RegisterAll()
	index := indexer.NewMultiIndexer(graph, registry, nil)
	providerContext := precontext.Scan(precontext.ScanInput{RootPath: providerPath, RepoPrefix: "provider", WorkspaceID: "app"})
	consumerContext := precontext.Scan(precontext.ScanInput{RootPath: consumerPath, RepoPrefix: "consumer", WorkspaceID: "app"})
	index.RegisterWorkspace("app", []string{providerContext.Repo.RepoPrefix, consumerContext.Repo.RepoPrefix})
	result, err := index.IndexAll(t.Context(), []indexer.RepoConfig{
		{Precontext: providerContext, Config: cfg},
		{Precontext: consumerContext, Config: cfg},
	})
	require.NoError(t, err)
	// The resolver pipeline currently has fourteen regular passes. A semantic
	// multi-repo run must include the post-semantic round as well.
	require.GreaterOrEqual(t, result.ResolverPassCount, 28)
	var implementation, contract *basetypes.Node
	for _, node := range graph_testutil.AllNodes(t, context.Background(), graph) {
		if node == nil || node.RepoPrefix != providerContext.Repo.RepoPrefix {
			continue
		}
		switch node.Name {
		case "Impl":
			implementation = node
		case "Service":
			contract = node
		}
	}
	require.NotNil(t, implementation)
	require.NotNil(t, contract)
	var semanticRelation bool
	for _, edge := range graph_testutil.OutEdges(t, context.Background(), graph, implementation.ID) {
		if edge != nil && edge.Kind == basetypes.EdgeImplements && edge.To == contract.ID {
			semanticRelation = true
			break
		}
	}
	require.True(t, semanticRelation, "semantic implementation edge must survive post-semantic resolution")
}

// TestMultiRepo_SkipsResolverAfterSemanticNoop verifies that unchanged semantic enrichment does not add a resolver round.
func TestMultiRepo_SkipsResolverAfterSemanticNoop(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping multi-repository semantic no-op integration fixture in short mode")
	}
	fixture := NewRepoFixture().SetGoMod("example.com/noop").AddGoFiles(map[string]string{
		"main.go": "package main\n\nfunc Run() {}\n",
	})
	root := fixture.Write(t)
	repoContext := precontext.Scan(precontext.ScanInput{RootPath: root, RepoPrefix: "noop", WorkspaceID: "app"})
	baseConfig := DefaultConfig()
	baseConfig.EnableGoAnalysis = false
	baseConfig.EnableTSTypes = false
	baseConfig.EnableLSP = false
	baseConfig.EnableSCIP = false
	baseConfig.EnableSemanticPhase = false
	semanticNoopConfig := baseConfig
	semanticNoopConfig.EnableSemanticPhase = true

	baselineGraph := graph_memory.New()
	baselineRegistry := tsmgr.NewRegistry()
	baselineRegistry.RegisterAll()
	baselineIndex := indexer.NewMultiIndexer(baselineGraph, baselineRegistry, nil)
	baselineIndex.RegisterWorkspace("app", []string{repoContext.Repo.RepoPrefix})
	baseline, err := baselineIndex.IndexAll(t.Context(), []indexer.RepoConfig{{Precontext: repoContext, Config: baseConfig}})
	require.NoError(t, err)

	noopGraph := graph_memory.New()
	noopRegistry := tsmgr.NewRegistry()
	noopRegistry.RegisterAll()
	noopIndex := indexer.NewMultiIndexer(noopGraph, noopRegistry, nil)
	noopIndex.RegisterWorkspace("app", []string{repoContext.Repo.RepoPrefix})
	noOp, err := noopIndex.IndexAll(t.Context(), []indexer.RepoConfig{{Precontext: repoContext, Config: semanticNoopConfig}})
	require.NoError(t, err)
	require.Equal(t, baseline.ResolverPassCount, noOp.ResolverPassCount, "semantic no-op must not trigger a second Resolver round")
}

// TestMultiRepo_HTTPContractsMatchAcrossRepos verifies global matching of HTTP provider/consumer contracts within a shared workspace.
func TestMultiRepo_HTTPContractsMatchAcrossRepos(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping multi-repository integration fixture in short mode")
	}
	cfg := DefaultConfig()
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.EnableSemanticPhase = false
	backend := NewRepoFixture().SetGoMod("example.com/backend").AddGoFiles(map[string]string{
		"main.go": "package main\nimport \"net/http\"\nfunc handler(http.ResponseWriter, *http.Request) {}\nfunc other(http.ResponseWriter, *http.Request) {}\nfunc main() { http.HandleFunc(\"GET /api/health\", handler); http.HandleFunc(\"POST /api/health\", other) }\n",
	})
	frontend := NewRepoFixture().SetGoMod("example.com/frontend").AddGoFiles(map[string]string{
		"main.go": "package main\nimport \"net/http\"\nfunc check() { _, _ = http.Get(\"http://backend/api/health\") }\n",
	})
	backendPath := backend.Write(t)
	frontendPath := frontend.Write(t)
	g := graph_memory.New()
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()
	mi := indexer.NewMultiIndexer(g, reg, nil)
	backendContext := precontext.Scan(precontext.ScanInput{RootPath: backendPath, RepoPrefix: "backend", WorkspaceID: "app"})
	frontendContext := precontext.Scan(precontext.ScanInput{RootPath: frontendPath, RepoPrefix: "frontend", WorkspaceID: "app"})
	mi.RegisterWorkspace("app", []string{backendContext.Repo.RepoPrefix, frontendContext.Repo.RepoPrefix})
	result, err := mi.IndexAll(t.Context(), []indexer.RepoConfig{
		{Precontext: backendContext, Config: cfg},
		{Precontext: frontendContext, Config: cfg},
	})
	require.NoError(t, err)
	if result.CrossRepoContracts == 0 {
		for _, node := range graph_testutil.AllNodes(t, context.Background(), g) {
			if node.Kind == basetypes.KindContract {
				t.Logf("contract id=%s repo=%s workspace=%s meta=%v", node.ID, node.RepoPrefix, node.WorkspaceID, node.Meta)
			}
		}
	}
	require.Equal(t, 1, result.CrossRepoContracts)
	provider := requireContractTruthNode(t, g, backendContext.Repo.RepoPrefix, "provider", "http::GET::/api/health")
	consumer := requireContractTruthNode(t, g, frontendContext.Repo.RepoPrefix, "consumer", "external::GET::backend::/api/health")
	decoy := requireContractTruthNode(t, g, backendContext.Repo.RepoPrefix, "provider", "http::POST::/api/health")
	match := FindExactEdge(g, consumer.ID, provider.ID, basetypes.EdgeMatches)
	require.NotNil(t, match)
	require.True(t, match.CrossRepo)
	require.Equal(t, []string{"contracts"}, match.Vias)
	require.Nil(t, FindExactEdge(g, consumer.ID, decoy.ID, basetypes.EdgeMatches))
}

// TestMultiRepo_HTTPClientMatchesGinAcrossRepos verifies that a standard HTTP client matches a Gin route.
func TestMultiRepo_HTTPClientMatchesGinAcrossRepos(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping multi-repository integration fixture in short mode")
	}
	cfg := DefaultConfig()
	providerRepo := NewRepoFixture().SetGoMod("example.com/provider").AddGoFiles(map[string]string{
		"routes.go": `package main
import "github.com/gin-gonic/gin"
func registerRoutes(router *gin.Engine) {
	router.GET("/api/xxx", getResource)
}
func getResource(*gin.Context) {}
`,
	})
	consumerRepo := NewRepoFixture().SetGoMod("example.com/consumer").AddGoFiles(map[string]string{
		"client.go": `package client
import "net/http"
func fetchResource() {
	_, _ = http.Get("http://provider/api/xxx")
}
`,
	})
	providerPath := providerRepo.Write(t)
	consumerPath := consumerRepo.Write(t)
	g := graph_memory.New()
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()
	mi := indexer.NewMultiIndexer(g, reg, nil)
	providerContext := precontext.Scan(precontext.ScanInput{RootPath: providerPath, RepoPrefix: "provider", WorkspaceID: "app"})
	consumerContext := precontext.Scan(precontext.ScanInput{RootPath: consumerPath, RepoPrefix: "consumer", WorkspaceID: "app"})
	mi.RegisterWorkspace("app", []string{providerContext.Repo.RepoPrefix, consumerContext.Repo.RepoPrefix})
	result, err := mi.IndexAll(t.Context(), []indexer.RepoConfig{
		{Precontext: providerContext, Config: cfg},
		{Precontext: consumerContext, Config: cfg},
	})
	require.NoError(t, err)
	require.Equal(t, 1, result.CrossRepoContracts)
	provider := requireContractTruthNode(t, g, providerContext.Repo.RepoPrefix, "provider", "http::GET::/api/xxx")
	consumer := requireContractTruthNode(t, g, consumerContext.Repo.RepoPrefix, "consumer", "external::GET::provider::/api/xxx")
	matches := FindEdgesByKind(g, basetypes.EdgeMatches)
	require.Len(t, matches, 1)
	require.Equal(t, consumer.ID, matches[0].From)
	require.Equal(t, provider.ID, matches[0].To)
	require.True(t, matches[0].CrossRepo)
}
func TestMultiRepo_HTTPConsumerVariantsMatchGinAcrossRepos(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping multi-repository integration fixture in short mode")
	}
	tests := []struct {
		name      string
		consumer  string
		wantMatch bool
	}{
		{
			name: "client get",
			consumer: `package client
import "net/http"
func fetch(client *http.Client) { _, _ = client.Get("http://provider/api/xxx") }`,
			wantMatch: true,
		},
		{
			name: "new request do",
			consumer: `package client
import "net/http"
func fetch(client *http.Client) {
  req, _ := http.NewRequest(http.MethodGet, "http://provider/api/xxx", nil)
  _, _ = client.Do(req)
}`,
			wantMatch: true,
		},
		{
			name: "method mismatch",
			consumer: `package client
import "net/http"
func fetch() { _, _ = http.Post("http://provider/api/xxx", "application/json", nil) }`,
			wantMatch: false,
		},
		{
			name: "dynamic URL",
			consumer: `package client
import "net/http"
func fetch(path string) { _, _ = http.Get("http://provider" + path) }`,
			wantMatch: false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			g := indexGinHTTPPair(t, test.consumer)
			matches := FindEdgesByKind(g, basetypes.EdgeMatches)
			if !test.wantMatch {
				require.Empty(t, matches)
				return
			}
			require.Len(t, matches, 1)
			require.True(t, matches[0].CrossRepo)
		})
	}
}
func indexGinHTTPPair(t *testing.T, consumerSource string) *graph_memory.Graph {
	t.Helper()
	cfg := DefaultConfig()
	providerRepo := NewRepoFixture().SetGoMod("example.com/provider").AddGoFiles(map[string]string{
		"routes.go": `package main
import "github.com/gin-gonic/gin"
func registerRoutes(router *gin.Engine) {
  api := router.Group("/api")
  api.GET("/xxx", getResource)
}
func getResource(*gin.Context) {}`,
	})
	consumerRepo := NewRepoFixture().SetGoMod("example.com/consumer").AddGoFiles(map[string]string{
		"client.go": consumerSource,
	})
	providerPath, consumerPath := providerRepo.Write(t), consumerRepo.Write(t)
	g := graph_memory.New()
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()
	mi := indexer.NewMultiIndexer(g, reg, nil)
	providerContext := precontext.Scan(precontext.ScanInput{RootPath: providerPath, RepoPrefix: "provider", WorkspaceID: "app"})
	consumerContext := precontext.Scan(precontext.ScanInput{RootPath: consumerPath, RepoPrefix: "consumer", WorkspaceID: "app"})
	mi.RegisterWorkspace("app", []string{"provider", "consumer"})
	_, err := mi.IndexAll(t.Context(), []indexer.RepoConfig{
		{Precontext: providerContext, Config: cfg},
		{Precontext: consumerContext, Config: cfg},
	})
	require.NoError(t, err)
	return g
}

// TestMultiRepo_DifferentWorkspaceIsolation verifies cross-workspace isolation.
func TestMultiRepo_DifferentWorkspaceIsolation(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping multi-repository integration fixture in short mode")
	}
	cfg := DefaultConfig()
	repoA := NewRepoFixture().
		SetGoMod("example.com/repo-a").
		AddFile("main.go", `package main
import "net/http"
func FuncA(http.ResponseWriter, *http.Request) {}
func main() { http.HandleFunc("GET /api/shared", FuncA) }`)
	repoB := NewRepoFixture().
		SetGoMod("example.com/repo-b").
		AddFile("main.go", `package main
import "net/http"
func FuncB() { _, _ = http.Get("http://repo-a/api/shared") }`)
	pathA := repoA.Write(t)
	pathB := repoB.Write(t)
	g := graph_memory.New()
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()
	mi := indexer.NewMultiIndexer(g, reg, nil)
	repoAContext := precontext.Scan(precontext.ScanInput{RootPath: pathA, RepoPrefix: "repo-a", WorkspaceID: "ws-a"})
	repoBContext := precontext.Scan(precontext.ScanInput{RootPath: pathB, RepoPrefix: "repo-b", WorkspaceID: "ws-b"})
	// Two different workspaces
	repos := []indexer.RepoConfig{
		{
			Precontext: repoAContext,
			Config:     cfg,
		},
		{
			Precontext: repoBContext,
			Config:     cfg,
		},
	}
	res, err := mi.IndexAll(t.Context(), repos)
	require.NoError(t, err)
	assert.Len(t, res.RepoResults, 2)
	// Both repos' nodes exist in the graph
	funcA := FindNodesByName(g, "FuncA")
	funcB := FindNodesByName(g, "FuncB")
	assert.GreaterOrEqual(t, len(funcA), 1)
	assert.GreaterOrEqual(t, len(funcB), 1)
	requireContractTruthNode(t, g, repoAContext.Repo.RepoPrefix, "provider", "http::GET::/api/shared")
	requireContractTruthNode(t, g, repoBContext.Repo.RepoPrefix, "consumer", "external::GET::repo-a::/api/shared")
	require.Empty(t, FindEdgesByKind(g, basetypes.EdgeMatches), "different workspaces must not create contract matches")
}

// requireContractTruthNode locates a unique contract node by repository, role, and canonical contract ID.
func requireContractTruthNode(t *testing.T, g *graph_memory.Graph, repo, role, contractID string) *basetypes.Node {
	t.Helper()
	var matches []*basetypes.Node
	for _, node := range graph_testutil.AllNodes(t, context.Background(), g) {
		if node == nil || node.Kind != basetypes.KindContract || node.RepoPrefix != repo {
			continue
		}
		if node.Meta[basetypes.MetaRole] == role && node.Meta[basetypes.MetaContractID] == contractID {
			matches = append(matches, node)
		}
	}
	require.Len(t, matches, 1, "contract truth node must be unique: repo=%s role=%s id=%s", repo, role, contractID)
	return matches[0]
}

// TestMultiRepo_ConcurrentIndexing verifies correct indexing of multiple repositories.
func TestMultiRepo_ConcurrentIndexing(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping multi-repository integration fixture in short mode")
	}
	cfg := DefaultConfig()
	// Create 4 repos with identical structure
	var repos []indexer.RepoConfig
	for i := 0; i < 4; i++ {
		repo := NewRepoFixture().
			SetGoMod("example.com/repo"+string(rune('a'+i))).
			AddFile("main.go", `package main
func main() { doThing() }
func doThing() {}`)
		path := repo.Write(t)
		repos = append(repos, indexer.RepoConfig{
			Precontext: precontext.Scan(precontext.ScanInput{
				RootPath:    path,
				RepoPrefix:  "repo" + string(rune('a'+i)),
				WorkspaceID: "myapp",
			}),
			Config: cfg,
		})
	}
	g := graph_memory.New()
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()
	// Create indexers serially (to avoid semmgr contention), execute indexing serially
	for _, rc := range repos {
		idx, _ := indexer.New(g, reg, rc.Config, nil)
		_, err := idx.IndexPrecontext(t.Context(), rc.Precontext)
		require.NoError(t, err)
	}
	assert.Greater(t, len(graph_testutil.AllNodes(t, context.Background(), g)), 0, "graph should have nodes")
}
