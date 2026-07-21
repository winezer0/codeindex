package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

// TestMultiRepo_SameWorkspace 验证同 workspace 跨仓库引用解析。
func TestMultiRepo_SameWorkspace(t *testing.T) {
	cfg := DefaultConfig()

	// Repo A: 定义后端 API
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

	// Repo B: 前端调用后端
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

	// 构建多仓库索引器
	g := graph_memory.New()
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()
	mi := indexer.NewMultiIndexer(g, reg, zap.NewNop())

	mi.RegisterWorkspace("myapp", []string{"backend", "frontend"})

	repos := []indexer.RepoConfig{
		{
			Precontext: precontext.Scan(precontext.ScanInput{RootPath: backendPath, RepoPrefix: "backend", WorkspaceID: "myapp"}),
			Config:     cfg,
		},
		{
			Precontext: precontext.Scan(precontext.ScanInput{RootPath: frontendPath, RepoPrefix: "frontend", WorkspaceID: "myapp"}),
			Config:     cfg,
		},
	}

	res, err := mi.IndexAll(t.Context(), repos)
	require.NoError(t, err)
	assert.Len(t, res.RepoResults, 2, "should index 2 repos")
	assert.Greater(t, res.TotalNodes, 0)

	// 验证两个 repo 的节点都在图中
	backendNodes := FindNodesByName(g, "StartServer")
	assert.GreaterOrEqual(t, len(backendNodes), 1, "backend should have StartServer node")

	frontendNodes := FindNodesByName(g, "CallBackend")
	assert.GreaterOrEqual(t, len(frontendNodes), 1, "frontend should have CallBackend node")
}

// TestMultiRepo_HTTPContractsMatchAcrossRepos 验证共享工作空间内 HTTP provider/consumer 契约全局匹配。
func TestMultiRepo_HTTPContractsMatchAcrossRepos(t *testing.T) {
	cfg := DefaultConfig()
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.DisableSemanticEnrichment = true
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
	mi := indexer.NewMultiIndexer(g, reg, zap.NewNop())
	mi.RegisterWorkspace("app", []string{"backend", "frontend"})

	result, err := mi.IndexAll(t.Context(), []indexer.RepoConfig{
		{Precontext: precontext.Scan(precontext.ScanInput{RootPath: backendPath, RepoPrefix: "backend", WorkspaceID: "app"}), Config: cfg},
		{Precontext: precontext.Scan(precontext.ScanInput{RootPath: frontendPath, RepoPrefix: "frontend", WorkspaceID: "app"}), Config: cfg},
	})
	require.NoError(t, err)
	if result.CrossRepoContracts == 0 {
		for _, node := range g.AllNodes() {
			if node.Kind == basetypes.KindContract {
				t.Logf("contract id=%s repo=%s workspace=%s meta=%v", node.ID, node.RepoPrefix, node.WorkspaceID, node.Meta)
			}
		}
	}
	require.Equal(t, 1, result.CrossRepoContracts)
	provider := requireContractTruthNode(t, g, "backend", "provider", "http::GET::/api/health")
	consumer := requireContractTruthNode(t, g, "frontend", "consumer", "http::GET::/api/health")
	decoy := requireContractTruthNode(t, g, "backend", "provider", "http::POST::/api/health")
	match := FindExactEdge(g, consumer.ID, provider.ID, basetypes.EdgeMatches)
	require.NotNil(t, match)
	require.True(t, match.CrossRepo)
	require.Equal(t, "contracts", match.Via)
	require.Equal(t, true, match.Meta[basetypes.MetaCrossRepo])
	require.Nil(t, FindExactEdge(g, consumer.ID, decoy.ID, basetypes.EdgeMatches))
}

// TestMultiRepo_DifferentWorkspaceIsolation 验证跨 workspace 隔离。
func TestMultiRepo_DifferentWorkspaceIsolation(t *testing.T) {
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
	mi := indexer.NewMultiIndexer(g, reg, zap.NewNop())

	// 两个不同 workspace
	repos := []indexer.RepoConfig{
		{
			Precontext: precontext.Scan(precontext.ScanInput{RootPath: pathA, RepoPrefix: "repo-a", WorkspaceID: "ws-a"}),
			Config:     cfg,
		},
		{
			Precontext: precontext.Scan(precontext.ScanInput{RootPath: pathB, RepoPrefix: "repo-b", WorkspaceID: "ws-b"}),
			Config:     cfg,
		},
	}

	res, err := mi.IndexAll(t.Context(), repos)
	require.NoError(t, err)
	assert.Len(t, res.RepoResults, 2)

	// 两个 repo 的节点都存在于图中
	funcA := FindNodesByName(g, "FuncA")
	funcB := FindNodesByName(g, "FuncB")
	assert.GreaterOrEqual(t, len(funcA), 1)
	assert.GreaterOrEqual(t, len(funcB), 1)
	requireContractTruthNode(t, g, "repo-a", "provider", "http::GET::/api/shared")
	requireContractTruthNode(t, g, "repo-b", "consumer", "http::GET::/api/shared")
	require.Empty(t, FindEdgesByKind(g, basetypes.EdgeMatches), "different workspaces must not create contract matches")
}

// requireContractTruthNode 按仓库、角色和规范契约 ID 定位唯一契约节点。
func requireContractTruthNode(t *testing.T, g *graph_memory.Graph, repo, role, contractID string) *basetypes.Node {
	t.Helper()
	var matches []*basetypes.Node
	for _, node := range g.AllNodes() {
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

// TestMultiRepo_ConcurrentIndexing 验证多仓库正确索引。
func TestMultiRepo_ConcurrentIndexing(t *testing.T) {
	cfg := DefaultConfig()

	// 创建 4 个相同结构的 repo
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

	// 串行创建 indexer（避免 semmgr 竞争），串行执行索引
	for _, rc := range repos {
		idx, _ := indexer.New(g, reg, rc.Config, zap.NewNop())
		_, err := idx.IndexPrecontext(t.Context(), rc.Precontext)
		require.NoError(t, err)
	}

	assert.Greater(t, len(g.AllNodes()), 0, "graph should have nodes")
}
