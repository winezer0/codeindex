package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
)

// TestJavaInvocationBindingsSurviveReopen checks actual calls and reconciled results on both stores.
func TestJavaInvocationBindingsSurviveReopen(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		for _, fixture := range []string{"callback", "field chain", "runtime"} {
			t.Run(backend+"/"+fixture, func(t *testing.T) {
				store, snapshot := callableParameterStore(t, backend)
				options := pipeline.FullValueFlowOptions()
				config := DefaultConfig()
				config.ParserOptions = options
				registry := tsmgr.NewRegistry()
				registry.RegisterAllWithOptions(options)
				idx, err := indexer.New(store, registry, config, nil)
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, idx.Close()) })
				root := otherFixturePath("full-value-flow/java")
				if fixture == "field chain" {
					root = otherFixturePath("java-chain")
				}
				if fixture == "runtime" {
					root, err = testfixture.Path("easy/java")
					require.NoError(t, err)
				}
				result, err := idx.IndexCtx(t.Context(), root)
				require.NoError(t, err)
				require.Empty(t, result.FailedFiles)
				assertJavaInvocationBinding(t, store, fixture)
				nodes, edges := graph_testutil.AllNodes(t, t.Context(), store), graph_testutil.AllEdges(t, t.Context(), store)
				store = snapshot()
				require.ElementsMatch(t, nodes, graph_testutil.AllNodes(t, t.Context(), store))
				require.ElementsMatch(t, edges, graph_testutil.AllEdges(t, t.Context(), store))
				assertJavaInvocationBinding(t, store, fixture)
			})
		}
	}
}

// assertJavaInvocationBinding requires source-owned closures and exact catalog or declared member targets.
func assertJavaInvocationBinding(t *testing.T, store graph_store.Store, fixture string) {
	t.Helper()
	file, owner, target, kind := "ReturnedCallback.java", "callback_returned_isolation", "closure@2", basetypes.KindClosure
	columns := []int{166, 256}
	if fixture == "field chain" {
		file, owner, target, kind = "ExternalUse.java", "run", "send", basetypes.KindMethod
		columns = []int{76}
	}
	if fixture == "runtime" {
		file, owner, target, kind = "common/VulnParent.java", "exec", "exec", basetypes.KindMethod
		columns = []int{13}
	}
	nodes := map[string]*basetypes.Node{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), store) {
		nodes[node.ID] = node
	}
	if fixture == "callback" {
		engine, err := traverse.NewEngine(t.Context(), store)
		require.NoError(t, err)
		baseline := languageBaseline{language: basetypes.LanguageJava, nodes: graph_testutil.AllNodes(t, t.Context(), store), engine: engine}
		for _, name := range []string{"callback_returned", "callback_returned_isolation", "callback_capture", "callback_capture_isolation"} {
			baseline.runCase(t, name)
		}
	}
	var observed []int
	results := 0
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		caller, callee := nodes[edge.From], nodes[edge.To]
		if fixture == "callback" && edge.Kind == basetypes.EdgeReturnsTo && caller != nil && caller.Kind == basetypes.KindClosure && callee != nil && callee.Name == "callback_returned_isolationOut" {
			require.Equal(t, 256, edge.SourceCol)
			creator := basetypes.CallableCreatorFromEdge(edge)
			require.True(t, creator.Valid())
			require.NotNil(t, nodes[creator.Callee])
			require.Equal(t, "returned_identity", nodes[creator.Callee].Name)
			results++
		}
		if edge.Kind != basetypes.EdgeCalls || edge.SourceFile != file || caller == nil || caller.Name != owner || callee == nil || callee.Name != target {
			continue
		}
		require.Equal(t, kind, callee.Kind)
		require.NotEmpty(t, edge.Meta[basetypes.MetaOccurrenceID])
		if fixture == "runtime" {
			require.Equal(t, "java.lang.Runtime.exec", callee.QualName)
			require.Equal(t, basetypes.ModuleStandardLibrary, callee.ModuleClass)
		}
		if fixture == "field chain" {
			require.Equal(t, "ExternalBox", callee.TypeName)
		}
		if fixture == "callback" {
			require.Equal(t, "ReturnedCallback.java", callee.FilePath)
			require.Equal(t, 2, callee.StartLine)
		}
		observed = append(observed, edge.SourceCol)
	}
	require.ElementsMatch(t, columns, observed)
	if fixture == "callback" {
		require.Equal(t, 1, results)
	}
}
