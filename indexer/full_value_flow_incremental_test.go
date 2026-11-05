package indexer_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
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

// TestFullValueFlowIncremental removes stale value bindings through update, deletion and recreation.
func TestFullValueFlowIncremental(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping actual source incremental lifecycle acceptance in short mode")
	}
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) { runFullValueIncremental(t, backend) })
	}
}

// runFullValueIncremental keeps one production query engine across published graph revisions.
func runFullValueIncremental(t *testing.T, backend string) {
	t.Helper()
	data, err := os.ReadFile(otherFixturePath("full-value-flow/java/Flow.java"))
	require.NoError(t, err)
	root := t.TempDir()
	path := filepath.Join(root, "Flow.java")
	require.NoError(t, os.WriteFile(path, data, 0600))
	store := routeRegistrationStore(t, backend)
	options := pipeline.FullValueFlowOptions()
	cfg := DefaultConfig()
	cfg.ParserOptions = options
	registry := tsmgr.NewRegistry()
	registry.RegisterAllWithOptions(options)
	idx, err := indexer.New(store, registry, cfg, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, idx.Close()) })
	indexed, err := idx.IndexCtx(t.Context(), root)
	require.NoError(t, err)
	require.Empty(t, indexed.FailedFiles)
	nodes := graph_testutil.AllNodes(t, t.Context(), store)
	source := languageBaselineEndpoint(t, nodes, "field_sameInput", true)
	target := languageBaselineEndpoint(t, nodes, "field_sameOut", false)
	request := graphquery.QueryRequest{Starts: []string{source.ID}, Targets: []string{target.ID}, Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true}}
	engine, err := traverse.NewEngine(t.Context(), store)
	require.NoError(t, err)
	before, err := engine.QueryContext(t.Context(), request)
	require.NoError(t, err)
	require.NotEmpty(t, before.Paths)
	previous, err := graph_store.CurrentAnalysisRevision(t.Context(), store)
	require.NoError(t, err)
	changed := strings.Replace(string(data), "holder.value = field_sameInput", "holder.other = field_sameInput", 1)
	require.NotEqual(t, string(data), changed)
	for _, step := range []struct {
		name    string
		content []byte
		found   bool
	}{{"update", []byte(changed), false}, {"delete", nil, false}, {"recreate", data, true}} {
		t.Run(step.name, func(t *testing.T) {
			if step.content == nil {
				require.NoError(t, os.Remove(path))
			} else {
				require.NoError(t, os.WriteFile(path, step.content, 0600))
			}
			updated, err := idx.ReindexFilesContext(t.Context(), root, []string{"Flow.java"})
			require.NoError(t, err)
			require.Empty(t, updated.FailedFiles)
			current, err := graph_store.CurrentAnalysisRevision(t.Context(), store)
			require.NoError(t, err)
			require.NotEqual(t, previous.ProjectionRevision, current.ProjectionRevision)
			previous = current
			result, err := engine.QueryContext(t.Context(), request)
			require.NoError(t, err)
			require.Equal(t, step.found, len(result.Paths) > 0)
		})
	}
}
