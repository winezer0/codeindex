package indexer_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
)

// TestFullValueFlowSQLiteReopen retains source identities and candidate proof across a real file reopen.
func TestFullValueFlowSQLiteReopen(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real source index and SQLite reopen acceptance in short mode")
	}
	root := otherFixturePath("full-value-flow/go")
	data, err := os.ReadFile(filepath.Join(root, "cases.json"))
	require.NoError(t, err)
	var cases []fullValueBaselineCase
	require.NoError(t, json.Unmarshal(data, &cases))
	path := filepath.Join(t.TempDir(), "full-value-flow.sqlite")
	store, err := graph_sqlite.Open(path)
	require.NoError(t, err)
	options := pipeline.FullValueFlowOptions()
	cfg := DefaultConfig()
	cfg.ParserOptions = options
	registry := tsmgr.NewRegistry()
	registry.RegisterAllWithOptions(options)
	idx, err := indexer.New(store, registry, cfg, nil)
	require.NoError(t, err)
	indexed, err := idx.IndexCtx(t.Context(), root)
	require.NoError(t, err)
	require.Empty(t, indexed.FailedFiles, "%+v", indexed.Errors)
	revision, err := graph_store.CurrentAnalysisRevision(t.Context(), store)
	require.NoError(t, err)
	nodes := graph_testutil.AllNodes(t, t.Context(), store)
	definitionDiagnostics := persistedDefinitionDiagnostics(t, nodes)
	require.NotEmpty(t, definitionDiagnostics, "native unknown accesses must retain original diagnostics before reopen")
	edges := graph_testutil.AllEdges(t, t.Context(), store)
	require.NoError(t, idx.Close())
	require.NoError(t, store.Close())
	store, err = graph_sqlite.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	reopenedRevision, err := graph_store.CurrentAnalysisRevision(t.Context(), store)
	require.NoError(t, err)
	// ProjectionRevision is instance-local; persisted analysis contract fields must survive reopening.
	revision.ProjectionRevision = reopenedRevision.ProjectionRevision
	require.Equal(t, revision, reopenedRevision)
	require.ElementsMatch(t, nodes, graph_testutil.AllNodes(t, t.Context(), store))
	require.Equal(t, definitionDiagnostics, persistedDefinitionDiagnostics(t, graph_testutil.AllNodes(t, t.Context(), store)))
	require.ElementsMatch(t, edges, graph_testutil.AllEdges(t, t.Context(), store))
	engine, err := traverse.NewEngine(t.Context(), store)
	require.NoError(t, err)
	for _, sample := range cases {
		t.Run(sample.Name, func(t *testing.T) {
			source, target := fullValueBaselineEndpoints(t, nodes, sample)
			request := graphquery.QueryRequest{Starts: []string{source.ID}, Targets: []string{target.ID}, Direction: querypolicy.DirectionForward,
				Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true,
					Scope:  querypolicy.GraphScope{WorkspaceID: source.WorkspaceID, RepoPrefix: source.RepoPrefix, ProjectID: source.ProjectID, ScopeID: source.ScopeID},
					Budget: querypolicy.Budget{MaxNodes: 256, MaxEdges: 512, MaxDepth: 16, MaxPaths: 32, MaxStates: 1024, MaxFanout: 32, MaxCandidates: 64}}}
			result, err := engine.QueryContext(t.Context(), request)
			require.NoError(t, err)
			assertFullValueGoLocationRegression(t, sample, result)
		})
	}
}

// persistedDefinitionDiagnostics decodes immutable provenance independently of metadata's in-memory JSON representation.
func persistedDefinitionDiagnostics(t *testing.T, nodes []*basetypes.Node) map[string][]basetypes.StageDiagnostic {
	t.Helper()
	output := map[string][]basetypes.StageDiagnostic{}
	for _, node := range nodes {
		diagnostics, err := basetypes.ValueFlowDiagnostics(node)
		require.NoError(t, err)
		if len(diagnostics) > 0 {
			output[node.ID] = diagnostics
		}
	}
	return output
}
