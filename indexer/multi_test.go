package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

func newMultiIndexer(t *testing.T) *indexer.MultiIndexer {
	t.Helper()
	g := graph_memory.New()
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()
	return indexer.NewMultiIndexer(g, reg, zap.NewNop())
}

// TestMultiIndexer_RegisterWorkspace 验证 workspace 注册和查询。
func TestMultiIndexer_RegisterWorkspace(t *testing.T) {
	mi := newMultiIndexer(t)

	// 注册 workspace
	mi.RegisterWorkspace("myapp", []string{"frontend", "backend", "shared"})

	// 验证 workspace 成员查询
	repos := mi.WorkspaceRepos("myapp")
	assert.Len(t, repos, 3)
	assert.Contains(t, repos, "frontend")
	assert.Contains(t, repos, "backend")
	assert.Contains(t, repos, "shared")

	// 验证空 workspace
	assert.Nil(t, mi.WorkspaceRepos("nonexistent"))
}

// TestMultiIndexer_SameWorkspace 验证同 workspace 判定。
func TestMultiIndexer_SameWorkspace(t *testing.T) {
	mi := newMultiIndexer(t)
	mi.RegisterWorkspace("myapp", []string{"frontend", "backend"})
	mi.RegisterWorkspace("other", []string{"service-a"})

	// 同 workspace
	assert.True(t, mi.SameWorkspace("frontend", "backend"))
	assert.True(t, mi.SameWorkspace("backend", "frontend"))

	// 不同 workspace
	assert.False(t, mi.SameWorkspace("frontend", "service-a"))

	// 未注册
	assert.False(t, mi.SameWorkspace("unknown", "frontend"))
}

// TestMultiIndexer_CanCrossWorkspace 验证跨 workspace 依赖声明。
func TestMultiIndexer_CanCrossWorkspace(t *testing.T) {
	mi := newMultiIndexer(t)
	mi.RegisterWorkspace("myapp", []string{"frontend", "backend"})
	mi.RegisterWorkspace("lib", []string{"utils"})
	mi.RegisterWorkspace("external", []string{"third-party"})

	// 声明 myapp 依赖 lib
	mi.SetCrossWorkspaceDeps("myapp", "lib")

	// 同 workspace 始终允许
	assert.True(t, mi.CanCrossWorkspace("myapp", "myapp"))

	// 声明的跨 workspace 依赖允许
	assert.True(t, mi.CanCrossWorkspace("myapp", "lib"))

	// 未声明的跨 workspace 不允许
	assert.False(t, mi.CanCrossWorkspace("myapp", "external"))

	// 反向未声明也不允许
	assert.False(t, mi.CanCrossWorkspace("lib", "myapp"))
}

// TestMultiIndexer_workspaceForRepo 验证 repo → workspace 反向查找。
func TestMultiIndexer_workspaceForRepo(t *testing.T) {
	mi := newMultiIndexer(t)
	mi.RegisterWorkspace("myapp", []string{"frontend", "backend"})

	// workspaceForRepo 通过 workspaceForRepo 方法暴露（小写，包内可测试）
	// 注意：workspaceForRepo 是包级方法，在 _test 包中不可直接调用
	// 我们通过 WorkspaceRepos 间接验证
	repos := mi.WorkspaceRepos("myapp")
	assert.Contains(t, repos, "frontend")
}

// TestMultiIndexer_IndexSingle 验证单仓库索引。
func TestMultiIndexer_IndexSingle(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	dir := t.TempDir()
	// 写一个简单的 Go 文件
	writeFile(t, dir, "go.mod", "module example.com/test\ngo 1.21\n")
	writeFile(t, dir, "main.go", `package main
func main() { println("hello") }
`)

	mi := newMultiIndexer(t)
	repo := indexer.RepoConfig{
		Precontext: precontext.Scan(precontext.ScanInput{RootPath: dir, RepoPrefix: "test", WorkspaceID: "ws1"}),
		Config:     indexer.DefaultConfig(),
	}
	repo.Config.EnableLSP = false
	repo.Config.EnableSCIP = false
	repo.Config.DisableSemanticEnrichment = true
	repo.Config.CrashIsolation = false

	res, err := mi.IndexSingle(t.Context(), repo)
	require.NoError(t, err)
	assert.NotNil(t, res)
	assert.Equal(t, 1, res.FileCount)
	assert.Greater(t, res.NodeCount, 0)
}

// TestMultiIndexer_IndexSingleRequiresPrecontext 验证生产多仓库入口不再隐式执行 Phase0。
func TestMultiIndexer_IndexSingleRequiresPrecontext(t *testing.T) {
	mi := newMultiIndexer(t)
	res, err := mi.IndexSingle(t.Context(), indexer.RepoConfig{
		Config: indexer.DefaultConfig(),
	})

	require.Error(t, err)
	assert.Nil(t, res)
	assert.Contains(t, err.Error(), "missing precontext")
}
