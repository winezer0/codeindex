package indexer3

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

// TestMultiIndexer_RegisterWorkspace 验证 workspace 注册。
func TestMultiIndexer_RegisterWorkspace(t *testing.T) {
	g := graph_memory.New()
	reg := tsmgr.NewRegistry()
	mi := NewMultiIndexer(g, reg, zap.NewNop())

	mi.RegisterWorkspace("myapp", []string{"frontend", "backend"})

	repos := mi.WorkspaceRepos("myapp")
	assert.Len(t, repos, 2)
	assert.Contains(t, repos, "frontend")
	assert.Contains(t, repos, "backend")
}

// TestMultiIndexer_SameWorkspace 验证同 workspace 判定。
func TestMultiIndexer_SameWorkspace(t *testing.T) {
	g := graph_memory.New()
	reg := tsmgr.NewRegistry()
	mi := NewMultiIndexer(g, reg, zap.NewNop())

	mi.RegisterWorkspace("myapp", []string{"frontend", "backend"})
	mi.RegisterWorkspace("lib", []string{"utils"})

	assert.True(t, mi.SameWorkspace("frontend", "backend"))
	assert.False(t, mi.SameWorkspace("frontend", "utils"))
}

// TestMultiIndexer_CanCrossWorkspace 验证跨 workspace 依赖。
func TestMultiIndexer_CanCrossWorkspace(t *testing.T) {
	g := graph_memory.New()
	reg := tsmgr.NewRegistry()
	mi := NewMultiIndexer(g, reg, zap.NewNop())

	mi.RegisterWorkspace("myapp", []string{"frontend"})
	mi.RegisterWorkspace("lib", []string{"utils"})
	mi.SetCrossWorkspaceDeps("myapp", "lib")

	assert.True(t, mi.CanCrossWorkspace("myapp", "lib"))
	assert.False(t, mi.CanCrossWorkspace("lib", "myapp"))
	// 同 workspace 始终允许
	assert.True(t, mi.CanCrossWorkspace("myapp", "myapp"))
}

// TestMultiIndexer_WorkspaceForRepo 验证反向查找。
func TestMultiIndexer_WorkspaceForRepo(t *testing.T) {
	g := graph_memory.New()
	reg := tsmgr.NewRegistry()
	mi := NewMultiIndexer(g, reg, zap.NewNop())

	// 通过 RegisterWorkspace 注册
	mi.RegisterWorkspace("myapp", []string{"frontend", "backend"})

	ws := mi.workspaceForRepo("frontend")
	assert.Equal(t, "myapp", ws)

	ws = mi.workspaceForRepo("unknown")
	assert.Empty(t, ws)
}

// TestMultiIndexer_EmptyWorkspace 验证空 workspace。
func TestMultiIndexer_EmptyWorkspace(t *testing.T) {
	g := graph_memory.New()
	reg := tsmgr.NewRegistry()
	mi := NewMultiIndexer(g, reg, zap.NewNop())

	repos := mi.WorkspaceRepos("nonexistent")
	assert.Empty(t, repos)
}
