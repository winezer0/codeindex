package indexer

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

// TestCppLocalSystemIsNotMaterializedAsStdlibExternal verifies that a local
// same-file system declaration shadows the standard-library annotation.
func TestCppLocalSystemIsNotMaterializedAsStdlibExternal(t *testing.T) {
	ctx := context.Background()
	store := graph_memory.New()
	root := t.TempDir()
	writeFileT(t, root, "handler.cpp", `#include <cstdlib>
void system(const char* cmd) { (void)cmd; }
void api_handler(const char* cmd) { system(cmd); }
`)

	registry := tsmgr.NewRegistry()
	registry.RegisterAll()
	cfg := DefaultConfig()
	cfg.DisableSemanticEnrichment = true
	idx, err := New(store, registry, cfg, zap.NewNop())
	require.NoError(t, err)
	t.Cleanup(func() { _ = idx.Close() })

	idx.Phase0PreScan(root)
	require.NotNil(t, idx.prectx)
	_, err = idx.indexPrecontext(ctx, idx.prectx, true)
	require.NoError(t, err)

	handler := findFunctionByName(t, store, "api_handler")
	require.NotNil(t, handler)
	edges, err := store.GetOutEdgesContext(ctx, handler.ID)
	require.NoError(t, err)
	target := findCommandTarget(edges, basetypes.LanguageCpp, []string{"system"})
	require.NotNil(t, target, "handler calls did not contain local system: %#v", edges)
	require.True(t, target.IsResolved, "local system should resolve to the same-file declaration")

	node, err := store.GetNodeContext(ctx, target.ID)
	require.NoError(t, err)
	require.NotNil(t, node)
	require.NotEqual(t, basetypes.ModuleStandardLibrary, node.ModuleClass, "local system must not become a standard-library external node")
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || edge.To != target.ID {
			continue
		}
		require.NotEqual(t, basetypes.ModuleStandardLibrary, edge.TargetModuleClass, "local system call must not carry standard-library provenance")
	}
}
