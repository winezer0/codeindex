//go:build lsp_integration

package indexer_test

import (
	"context"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
	"github.com/winezer0/semantic/lspprovider"
	"github.com/winezer0/semantic/semmgr"
	"github.com/winezer0/semantic/semtypes"
	"go.uber.org/zap"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/indexer"
)

// TestIndexCrossFileGoFixtureWithGopls checks whether gopls enriches the Go interface chain.
func TestIndexCrossFileGoFixtureWithGopls(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping LSP cross-file fixture in short mode")
	}
	fixture := crossFileFixturePath(t)
	idx, graph := newASTOnlyIndexer(t)
	defer idx.Close()

	_, err := idx.IndexCtx(t.Context(), fixture)
	require.NoError(t, err)

	store := memstore.NewMemoryStore(graph_testutil.AllNodes(t, context.Background(), graph), graph_testutil.AllEdges(t, context.Background(), graph))
	mgr := semmgr.NewManager(semtypes.Config{
		Enabled:        true,
		TimeoutSeconds: 120,
		LSP:            lspprovider.DefaultLSPConfigs(),
	}, zap.NewNop())
	mgr.RegisterBuiltinProviders()
	defer mgr.Close()

	if provider := mgr.LSPProvider(); provider == nil || !provider.Available() {
		t.Skip("gopls is unavailable")
	}
	results, err := mgr.EnrichAll(store, map[string]string{"": fixture})
	require.NoError(t, err)
	require.NotEmpty(t, results)

	assertGoplsInterfaceEdges(t, store)
}

// newASTOnlyIndexer creates a parser graph without the indexer's semantic providers.
func newASTOnlyIndexer(t *testing.T) (*indexer.Indexer, *graph_memory.Graph) {
	t.Helper()
	return NewIndexerForTest(t, DefaultConfig())
}

// assertGoplsInterfaceEdges verifies implementation edges and the concrete dispatch evidence.
func assertGoplsInterfaceEdges(t *testing.T, store *memstore.MemoryStore) {
	t.Helper()
	interfaceNode := graph_testutil.NodeByQualName(t, context.Background(), store, "services.Runner")
	implementationNode := graph_testutil.NodeByQualName(t, context.Background(), store, "services.ShellRunner")
	implementationMethod := graph_testutil.NodeByQualName(t, context.Background(), store, "services.ShellRunner.Run")
	require.NotNil(t, interfaceNode)
	require.NotNil(t, implementationNode)
	require.NotNil(t, implementationMethod)

	require.True(t, hasEdge(store, implementationNode.ID, interfaceNode.ID, basetypes.EdgeImplements),
		"gopls should report ShellRunner implements Runner")

	if hasCallPathInStore(store, "services.RunWithInterface", "services.ShellRunner.Run") {
		t.Log("gopls produced a concrete interface dispatch call")
		return
	}
	logConcreteMethodEvidence(t, store, "services.RunWithInterface", implementationMethod.ID)
	t.Log("gopls reported interface implementation, but not a concrete dispatch call")
}

// logConcreteMethodEvidence reports non-call edges that still identify the concrete method.
func logConcreteMethodEvidence(t *testing.T, store *memstore.MemoryStore, fromQualName, targetID string) {
	t.Helper()
	from := graph_testutil.NodeByQualName(t, context.Background(), store, fromQualName)
	if from == nil {
		t.Log("gopls produced no source node for the interface call")
		return
	}
	for _, edge := range graph_testutil.OutEdges(t, context.Background(), store, from.ID) {
		if edge != nil && edge.To == targetID {
			t.Logf("gopls concrete method evidence: kind=%s origin=%s", edge.Kind, edge.Origin)
		}
	}
}

// hasEdge checks an exact edge in a semantic memory store.
func hasEdge(store *memstore.MemoryStore, from, to string, kind basetypes.EdgeKind) bool {
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), store) {
		if edge != nil && edge.From == from && edge.To == to && edge.Kind == kind {
			return true
		}
	}
	return false
}

// hasCallPathInStore checks calls edges between qualified graph nodes.
func hasCallPathInStore(store *memstore.MemoryStore, fromQualName, toQualName string) bool {
	from := graph_testutil.NodeByQualName(t, context.Background(), store, fromQualName)
	to := graph_testutil.NodeByQualName(t, context.Background(), store, toQualName)
	if from == nil || to == nil {
		return false
	}
	queue := []string{from.ID}
	visited := map[string]bool{from.ID: true}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, edge := range graph_testutil.OutEdges(t, context.Background(), store, current) {
			if edge == nil || edge.Kind != basetypes.EdgeCalls || visited[edge.To] {
				continue
			}
			if edge.To == to.ID {
				return true
			}
			visited[edge.To] = true
			queue = append(queue, edge.To)
		}
	}
	return false
}
