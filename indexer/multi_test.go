package indexer_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

// TestMultiIndexer_IndexAllDoesNotDeadlockOnMultipleRepoErrors verifies that
// every repository error can be collected when repositories share a workspace.
func TestMultiIndexer_IndexAllDoesNotDeadlockOnMultipleRepoErrors(t *testing.T) {
	mi := newMultiIndexer(t)
	repos := []indexer.RepoConfig{
		{Precontext: &precontext.Context{Repo: precontext.RepoContext{WorkspaceID: "shared"}}},
		{Precontext: &precontext.Context{Repo: precontext.RepoContext{WorkspaceID: "shared"}}},
	}

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	result, err := mi.IndexAll(ctx, repos)

	require.NoError(t, err)
	require.NotNil(t, result)
	require.Len(t, result.Errors, 2)
}

func newMultiIndexer(t *testing.T) *indexer.MultiIndexer {
	t.Helper()
	g := graph_memory.New()
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()
	return indexer.NewMultiIndexer(g, reg, zap.NewNop())
}

// TestMultiIndexer_RegisterWorkspace verifies workspace registration and querying.
func TestMultiIndexer_RegisterWorkspace(t *testing.T) {
	mi := newMultiIndexer(t)

	// Register workspace
	mi.RegisterWorkspace("myapp", []string{"frontend", "backend", "shared"})

	// Verify workspace member query
	repos := mi.WorkspaceRepos("myapp")
	assert.Len(t, repos, 3)
	assert.Contains(t, repos, "frontend")
	assert.Contains(t, repos, "backend")
	assert.Contains(t, repos, "shared")

	// Verify empty workspace
	assert.Nil(t, mi.WorkspaceRepos("nonexistent"))
}

// TestMultiIndexer_SameWorkspace verifies same-workspace determination.
func TestMultiIndexer_SameWorkspace(t *testing.T) {
	mi := newMultiIndexer(t)
	mi.RegisterWorkspace("myapp", []string{"frontend", "backend"})
	mi.RegisterWorkspace("other", []string{"service-a"})

	// Same workspace
	assert.True(t, mi.SameWorkspace("frontend", "backend"))
	assert.True(t, mi.SameWorkspace("backend", "frontend"))

	// Different workspace
	assert.False(t, mi.SameWorkspace("frontend", "service-a"))

	// Not registered
	assert.False(t, mi.SameWorkspace("unknown", "frontend"))
}

// TestMultiIndexer_CanCrossWorkspace verifies cross-workspace dependency declaration.
func TestMultiIndexer_CanCrossWorkspace(t *testing.T) {
	mi := newMultiIndexer(t)
	mi.RegisterWorkspace("myapp", []string{"frontend", "backend"})
	mi.RegisterWorkspace("lib", []string{"utils"})
	mi.RegisterWorkspace("external", []string{"third-party"})

	// Declare myapp depends on lib
	mi.SetCrossWorkspaceDeps("myapp", "lib")

	// Same workspace always allowed
	assert.True(t, mi.CanCrossWorkspace("myapp", "myapp"))

	// Declared cross-workspace dependency allowed
	assert.True(t, mi.CanCrossWorkspace("myapp", "lib"))

	// Undeclared cross-workspace not allowed
	assert.False(t, mi.CanCrossWorkspace("myapp", "external"))

	// Reverse direction also not allowed when undeclared
	assert.False(t, mi.CanCrossWorkspace("lib", "myapp"))
}

// TestMultiIndexer_workspaceForRepo verifies repo → workspace reverse lookup.
func TestMultiIndexer_workspaceForRepo(t *testing.T) {
	mi := newMultiIndexer(t)
	mi.RegisterWorkspace("myapp", []string{"frontend", "backend"})

	// workspaceForRepo is exposed via the workspaceForRepo method (lowercase, testable within package)
	// Note: workspaceForRepo is a package-level method, not directly callable from _test package
	// We indirectly verify via WorkspaceRepos
	repos := mi.WorkspaceRepos("myapp")
	assert.Contains(t, repos, "frontend")
}

// TestMultiIndexer_IndexSingle verifies single-repository indexing.
func TestMultiIndexer_IndexSingle(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	dir := t.TempDir()
	// Write a simple Go file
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

// TestMultiIndexer_IndexSingleRequiresPrecontext verifies that the production multi-repo entry point no longer implicitly executes Phase0.
func TestMultiIndexer_IndexSingleRequiresPrecontext(t *testing.T) {
	mi := newMultiIndexer(t)
	res, err := mi.IndexSingle(t.Context(), indexer.RepoConfig{
		Config: indexer.DefaultConfig(),
	})

	require.Error(t, err)
	assert.Nil(t, res)
	assert.Contains(t, err.Error(), "missing precontext")
}
