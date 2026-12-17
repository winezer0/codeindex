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
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
)

// TestFullValueFlowSQLiteReopen retains source identities and candidate proof across a real file reopen.
func TestFullValueFlowSQLiteReopen(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real source index and SQLite reopen acceptance in short mode")
	}
	root, err := testfixture.Path("others/full-value-flow/go")
	require.NoError(t, err)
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
	definitionGapCodes := persistedValueFlowGapCodes(t, nodes)
	require.NotEmpty(t, definitionGapCodes, "native unknown accesses must retain compact incompleteness codes")
	require.Empty(t, persistedValueFlowDiagnostics(t, nodes), "completed indexing must not retain verbose per-node diagnostic details")
	require.Positive(t, indexed.Quality.DiagnosticCounts[basetypes.GapValueDefinitionMissing], "the bounded index result must retain diagnostic counts")
	var locatedQualitySample bool
	for _, sample := range indexed.Quality.DiagnosticSamples {
		locatedQualitySample = locatedQualitySample || sample.Detail.Code == basetypes.GapValueDefinitionMissing && sample.Detail.Line > 0 && sample.Detail.Column > 0
	}
	require.True(t, locatedQualitySample, "bounded index diagnostics should keep a located example")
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
	reopenedNodes := graph_testutil.AllNodes(t, t.Context(), store)
	require.Empty(t, persistedValueFlowDiagnostics(t, reopenedNodes))
	require.Equal(t, definitionGapCodes, persistedValueFlowGapCodes(t, reopenedNodes))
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

func persistedValueFlowDiagnostics(t *testing.T, nodes []*basetypes.Node) map[string][]basetypes.StageDiagnostic {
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

func persistedValueFlowGapCodes(t *testing.T, nodes []*basetypes.Node) map[string][]string {
	t.Helper()
	output := map[string][]string{}
	for _, node := range nodes {
		codes := basetypes.ValueFlowGapCodes(node)
		if len(codes) > 0 {
			output[node.ID] = codes
		}
	}
	return output
}
