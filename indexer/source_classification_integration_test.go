package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestSourceClassesSurviveIncremental verifies the shared parse boundary
// and later enrichment/publication using the same real source for both backends.
// It remains enabled in short mode as a core ownership/publication regression.
func TestSourceClassesSurviveIncremental(t *testing.T) {
	root, err := testfixture.Path("others/go-sec-code")
	require.NoError(t, err)
	var memoryClasses map[string]basetypes.ModuleClass
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var store graph_store.ContextGraphWriter = graph_memory.New()
			if backend == "sqlite" {
				sqlite, openErr := graph_sqlite.Open(filepath.Join(t.TempDir(), "index.sqlite"))
				require.NoError(t, openErr)
				t.Cleanup(func() { require.NoError(t, sqlite.Close()) })
				store = sqlite
			}
			config := indexer.DefaultConfig()
			config.CrashIsolation = false
			config.EnableLSP = false
			config.EnableSemanticPhase = false
			config.MaxWorkers = 1
			idx, newErr := indexer.New(store, indexer.NewRegistry(), config, nil)
			require.NoError(t, newErr)
			t.Cleanup(func() { require.NoError(t, idx.Close()) })
			result, indexErr := idx.IndexCtx(t.Context(), root)
			require.NoError(t, indexErr)
			require.Empty(t, result.FailedFiles)
			before := sourceClasses(t, store)
			require.NotEmpty(t, before)
			if backend == "memory" {
				memoryClasses = before
			} else {
				require.Equal(t, memoryClasses, before)
			}
			_, indexErr = idx.ReindexFilesContext(t.Context(), root, []string{"pkg/handler/unsafe/untar.go", "pkg/core/server.go", "pkg/handler/user.go", "main.go", "pkg/router.go", "pkg/conf/conf.go"})
			require.NoError(t, indexErr)
			require.Equal(t, before, sourceClasses(t, store))
		})
	}
}

// sourceClasses captures complete source identity and ownership across backends.
func sourceClasses(t *testing.T, store graph_store.ContextGraphWriter) map[string]basetypes.ModuleClass {
	t.Helper()
	reader, ok := store.(graph_store.ContextSnapshotReader)
	require.True(t, ok)
	nodes, err := reader.AllNodesContext(t.Context())
	require.NoError(t, err)
	classes := make(map[string]basetypes.ModuleClass)
	kinds := make(map[basetypes.NodeKind]bool)
	service, err := queryserv.NewService(store)
	require.NoError(t, err)
	for _, node := range nodes {
		if assertArtifactClass(t, node) {
			classes[node.ID] = node.ModuleClass
		}
		switch node.Kind {
		case basetypes.KindFile, basetypes.KindFunction, basetypes.KindMethod,
			basetypes.KindType, basetypes.KindInterface, basetypes.KindField,
			basetypes.KindParam, basetypes.KindLocal, basetypes.KindVariable,
			basetypes.KindConstant, basetypes.KindClosure:
		default:
			continue
		}
		if (node.Kind == basetypes.KindFile || basetypes.HasSourceLocation(node)) && !basetypes.IsExternalNode(node) && node.DeclarationOrigin == basetypes.DeclarationSource {
			classes[node.ID] = node.ModuleClass
			if !kinds[node.Kind] || node.Name == "Server" || node.Name == "User" {
				assertSourceClassAPI(t, service, node)
			}
			kinds[node.Kind] = true
			require.Equal(t, basetypes.ModuleLocalProject, node.ModuleClass, "%s", node.ID)
		}
	}
	for _, kind := range []basetypes.NodeKind{basetypes.KindFile, basetypes.KindFunction, basetypes.KindMethod, basetypes.KindType, basetypes.KindField, basetypes.KindParam, basetypes.KindLocal, basetypes.KindClosure} {
		require.True(t, kinds[kind], "missing source kind %s", kind)
	}
	return classes
}

// assertArtifactClass verifies producer-specific ownership on the shared fixture.
func assertArtifactClass(t *testing.T, node *basetypes.Node) bool {
	t.Helper()
	switch node.Kind {
	case basetypes.KindModule:
		require.Equal(t, basetypes.ModuleDependency, node.ModuleClass, "%s", node.ID)
	case basetypes.KindEvent:
		require.Equal(t, basetypes.ModuleLocalProject, node.ModuleClass, "%s", node.ID)
	case basetypes.KindContract:
		want := basetypes.ModuleUnknown
		if node.Meta[basetypes.MetaRole] == "provider" {
			want = basetypes.ModuleLocalProject
			require.Equal(t, string(basetypes.ContractBindingResolved), node.Meta[basetypes.MetaContractBindingStatus], "%s", node.ID)
			require.NotContains(t, node.Meta, basetypes.MetaContractBindingReason)
		}
		require.Equal(t, want, node.ModuleClass, "%s", node.ID)
	case basetypes.KindConfigKey:
		require.Equal(t, basetypes.ModuleUnknown, node.ModuleClass, "%s", node.ID)
	default:
		return false
	}
	return true
}

// assertSourceClassAPI verifies ownership survives the public symbol projection.
func assertSourceClassAPI(t *testing.T, service *queryserv.Service, node *basetypes.Node) {
	t.Helper()
	detail, err := service.GetSymbolContext(t.Context(), toolscontract.SymbolContextRequest{ID: node.ID, MaxEdges: 1})
	require.NoError(t, err)
	require.Equal(t, node.ID, detail.Node.ID)
	require.Equal(t, basetypes.ModuleLocalProject, detail.Node.ModuleClass)
}
