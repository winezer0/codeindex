package indexer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/tsmgr"
)

// TestPhase0PreLoadsTsAlias verifies Phase 0 caches alias configuration for binding resolution.
func TestPhase0PreLoadsTsAlias(t *testing.T) {
	dir := t.TempDir()
	writeTSAliasFixture(t, dir, "tsconfig.json", `{"compilerOptions":{"baseUrl":"./src","paths":{"@/*":["lib/*"]}}}`)
	writeTSAliasFixture(t, dir, "src/lib/helper.ts", `export function helper() { return 1 }`)
	registry := tsmgr.NewRegistry()
	require.NoError(t, registry.RegisterAll())
	t.Cleanup(func() { require.NoError(t, registry.Close()) })
	idx, err := New(graph_memory.New(), registry, DefaultConfig(), nil)
	require.NoError(t, err)
	idx.Phase0PreScan(dir)
	require.NotNil(t, idx.prectx)
	first := idx.prectx.TSAliasCache.LoadCollection(idx.prectx.Repo.RepoPrefix, dir)
	require.NotNil(t, first)
	require.NotEmpty(t, first.Maps())
	second := idx.prectx.TSAliasCache.LoadCollection(idx.prectx.Repo.RepoPrefix, dir)
	require.Same(t, first, second)
}

func writeTSAliasFixture(t *testing.T, root, name, content string) {
	t.Helper()
	filePath := filepath.Join(root, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(filePath), 0755))
	require.NoError(t, os.WriteFile(filePath, []byte(content), 0644))
}
