package indexer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type failingSidecarStore struct {
	*graph_sqlite.Store
	fail bool
}

func (s *failingSidecarStore) AddShadowSidecarsContext(ctx context.Context, snapshot graph_store.SidecarSnapshot) error {
	if s.fail {
		return errors.New("injected sidecar publication failure")
	}
	return s.Store.AddShadowSidecarsContext(ctx, snapshot)
}
func TestReindexFilesContextKeepsResolverWhenPublicationFails(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/rollback\ngo 1.21\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nfunc Run() {}\n"), 0644))
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "graph.sqlite"))
	require.NoError(t, err)
	defer store.Close()
	backend := &failingSidecarStore{Store: store}
	idx, err := New(backend, NewRegistry(), DefaultConfig(), nil)
	require.NoError(t, err)
	defer idx.Close()
	_, err = idx.IndexCtx(t.Context(), root)
	require.NoError(t, err)
	originalResolver := idx.resolver
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nfunc RunV2() {}\n"), 0644))
	backend.fail = true
	_, err = idx.ReindexFilesContext(t.Context(), root, []string{"main.go"})
	require.Error(t, err)
	require.Same(t, originalResolver, idx.resolver)
	nodes, err := backend.GetFileNodesContext(t.Context(), "main.go")
	require.NoError(t, err)
	require.Len(t, nodes, 2)
	require.Contains(t, nodeNames(nodes), "Run")
	require.NotContains(t, nodeNames(nodes), "RunV2")
}

// TestReindexFilesContextRebindsResolverToPublishedGraph verifies that a
// successful staged publication does not leave the resolver attached to the
// discarded staging graph.
func TestReindexFilesContextRebindsResolverToPublishedGraph(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/rebind\ngo 1.21\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nfunc Run() {}\n"), 0644))

	graph := graph_memory.New()
	idx, err := New(graph, NewRegistry(), DefaultConfig(), nil)
	require.NoError(t, err)
	defer idx.Close()
	_, err = idx.IndexCtx(t.Context(), root)
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nfunc RunV2() {}\n"), 0644))
	_, err = idx.ReindexFilesContext(t.Context(), root, []string{"main.go"})
	require.NoError(t, err)
	require.Same(t, graph, idx.resolver.Graph())
}

func nodeNames(nodes []*basetypes.Node) []string {
	result := make([]string, 0, len(nodes))
	for _, node := range nodes {
		if node != nil {
			result = append(result, node.Name)
		}
	}
	return result
}
