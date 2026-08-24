package indexer

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

func TestIndexCtxSQLiteRegistersProjectScopes(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping SQLite indexer integration fixture in short mode")
	}
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/app\ngo 1.21\n"), 0o644))
	nested := filepath.Join(root, "services", "api")
	require.NoError(t, os.MkdirAll(nested, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(nested, "go.mod"), []byte("module example.com/api\ngo 1.21\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(nested, "api.go"), []byte("package api\nfunc Handle() {}\n"), 0o644))

	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "index.sqlite"))
	require.NoError(t, err)
	defer store.Close()
	registry := tsmgr.NewRegistry()
	registry.RegisterAll()
	cfg := DefaultConfig()
	cfg.RepoPrefix = "repo"
	cfg.WorkspaceID = "workspace"
	idx, err := New(store, registry, cfg, zap.NewNop())
	require.NoError(t, err)
	defer idx.Close()

	_, err = idx.IndexCtx(context.Background(), root)
	require.NoError(t, err)
	project, ok := idx.prectx.ProjectIndex.LookupRelPath("services/api/api.go")
	require.True(t, ok)
	scopeID, err := scope.BuildScopeID(idx.prectx.Repo.WorkspaceID, idx.prectx.Repo.RepoPrefix, project.ID)
	require.NoError(t, err)
	registered, found, err := store.GetScopeContext(context.Background(), scopeID)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, scopeID, registered.ScopeID)
	require.Equal(t, project.ID, registered.ProjectID)
}
