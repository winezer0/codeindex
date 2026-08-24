//go:build goanalysis_integration

package indexer_test

import (
	"context"
	"path/filepath"
	"runtime"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
	"github.com/winezer0/semantic/semtypes"
	"go.uber.org/zap"
)

// TestDefaultGoAnalysisResolvesImplicitInterface verifies that the default indexer
// pipeline adds a cross-file Go implicit implementation edge without LSP or SCIP.
func TestDefaultGoAnalysisResolvesImplicitInterface(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "go.mod", "module example.com/defaultiface\n\ngo 1.21\n")
	writeFile(t, dir, "contract.go", `package example

type Greeter interface {
	Greet() string
}
`)
	writeFile(t, dir, "implementation.go", `package example

type EnglishGreeter struct{}

func (EnglishGreeter) Greet() string {
	return "hello"
}
`)

	cfg := indexer.DefaultConfig()
	cfg.CrashIsolation = false
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.EnableTSTypes = false

	graph := graph_memory.New()
	registry := tsmgr.NewRegistry()
	registry.RegisterAll()
	idx, err := indexer.New(graph, registry, cfg, zap.NewNop())
	require.NoError(t, err)
	defer func() { require.NoError(t, idx.Close()) }()

	_, err = idx.IndexCtx(t.Context(), dir)
	require.NoError(t, err)

	greeter := findGoNode(graph_testutil.AllNodes(t, context.Background(), graph), basetypes.KindInterface, "Greeter")
	implementation := findGoNode(graph_testutil.AllNodes(t, context.Background(), graph), basetypes.KindType, "EnglishGreeter")
	require.NotNil(t, greeter)
	require.NotNil(t, implementation)

	edge := findGoEdge(graph_testutil.OutEdges(t, context.Background(), graph, implementation.ID), greeter.ID, basetypes.EdgeImplements)
	require.NotNil(t, edge, "default goanalysis should add the implicit implementation edge")
	require.Equal(t, "go-typecheck", edge.Meta[basetypes.MetaSemanticSource])

	status := findProviderStatus(idx.SemanticMgr().Stats(), "go-typecheck")
	require.NotNil(t, status)
	require.NotNil(t, status.LastResult)
}

// TestDefaultGoAnalysisResolvesTestdataGoInterface verifies the default Go provider against the repository fixture.
func TestDefaultGoAnalysisResolvesTestdataGoInterface(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping testdata semantic integration fixture in short mode")
	}
	_, testFile, _, ok := runtime.Caller(0)
	require.True(t, ok)
	codeindexRoot := filepath.Clean(filepath.Join(filepath.Dir(testFile), ".."))
	fixture := filepath.Join(codeindexRoot, "testdata", "go")

	cfg := indexer.DefaultConfig()
	cfg.CrashIsolation = false
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.EnableTSTypes = false

	graph := graph_memory.New()
	registry := tsmgr.NewRegistry()
	registry.RegisterAll()
	idx, err := indexer.New(graph, registry, cfg, zap.NewNop())
	require.NoError(t, err)
	defer func() { require.NoError(t, idx.Close()) }()

	_, err = idx.IndexCtx(t.Context(), fixture)
	require.NoError(t, err)

	runner := findGoNode(graph_testutil.AllNodes(t, context.Background(), graph), basetypes.KindInterface, "VulnRunner")
	implementation := findGoNode(graph_testutil.AllNodes(t, context.Background(), graph), basetypes.KindType, "InterfaceImpl")
	require.NotNil(t, runner)
	require.NotNil(t, implementation)

	edge := findGoEdge(graph_testutil.OutEdges(t, context.Background(), graph, implementation.ID), runner.ID, basetypes.EdgeImplements)
	require.NotNil(t, edge, "default goanalysis should resolve InterfaceImpl -> VulnRunner from testdata/go")
	require.Equal(t, basetypes.RelationSubtypeInferredMethodSet, edge.Meta[basetypes.MetaRelationSubtype])

	status := findProviderStatus(idx.SemanticMgr().Stats(), "go-typecheck")
	require.NotNil(t, status)
	require.NotNil(t, status.LastResult)
	require.Empty(t, status.LastResult.Diagnostics)
}

// findGoNode finds a Go node by kind and name.
func findGoNode(nodes []*basetypes.Node, kind basetypes.NodeKind, name string) *basetypes.Node {
	for _, node := range nodes {
		if node != nil && node.Language == basetypes.LanguageGo && node.Kind == kind && node.Name == name {
			return node
		}
	}
	return nil
}

// findGoEdge finds an edge by target and relationship kind.
func findGoEdge(edges []*basetypes.Edge, target string, kind basetypes.EdgeKind) *basetypes.Edge {
	for _, edge := range edges {
		if edge != nil && edge.To == target && edge.Kind == kind {
			return edge
		}
	}
	return nil
}

// findProviderStatus finds a semantic provider status by provider name.
func findProviderStatus(statuses []semtypes.ProviderStatus, name string) *semtypes.ProviderStatus {
	for i := range statuses {
		if statuses[i].Name == name {
			return &statuses[i]
		}
	}
	return nil
}
