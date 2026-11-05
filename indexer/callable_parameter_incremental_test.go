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

// TestCallableParameterIncremental rejects stale callback paths after update and deletion.
func TestCallableParameterIncremental(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping eleven-language source reindex callback lifecycle in short mode")
	}
	for _, fixture := range []string{"go/callback_parameter.go", "python/flow.py", "javascript/flow.js", "typescript/flow.ts", "php/flow.php", "java/Flow.java", "csharp/Flow.cs", "cpp/flow.cpp", "rust/flow.rs", "kotlin/Flow.kt", "c/flow.c"} {
		for _, backend := range []string{"memory", "sqlite"} {
			t.Run(fixture+"/"+backend, func(t *testing.T) { runCallableParameterIncremental(t, fixture, backend) })
		}
	}
}

// runCallableParameterIncremental keeps the same production engine across every graph publication.
func runCallableParameterIncremental(t *testing.T, fixture, backend string) {
	t.Helper()
	data, err := os.ReadFile(otherFixturePath("full-value-flow/" + fixture))
	require.NoError(t, err)
	root := t.TempDir()
	name := filepath.Base(fixture)
	path := filepath.Join(root, name)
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
	source := languageBaselineEndpoint(t, nodes, "callback_parameterInput", true)
	target := languageBaselineEndpoint(t, nodes, "callback_parameterOut", false)
	engine, err := traverse.NewEngine(t.Context(), store)
	require.NoError(t, err)
	request := graphquery.QueryRequest{Starts: []string{source.ID}, Targets: []string{target.ID},
		Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true, Scope: querypolicy.GraphScope{ScopeID: source.ScopeID},
			Budget: querypolicy.Budget{MaxNodes: 256, MaxEdges: 512, MaxDepth: 16, MaxPaths: 32, MaxStates: 1024, MaxCandidates: 64}}}
	before, err := engine.QueryContext(t.Context(), request)
	require.NoError(t, err)
	require.NotEmpty(t, before.Paths)
	oldCall, cleanCall := "invoke_callback(selected, callback_parameterInput)", "invoke_callback(selected, \"safe\")"
	if strings.HasPrefix(fixture, "php/") {
		oldCall, cleanCall = "invoke_callback($selected, $callback_parameterInput)", "invoke_callback($selected, \"safe\")"
	}
	if strings.HasPrefix(fixture, "rust/") {
		cleanCall = "invoke_callback(selected, String::new())"
	}
	changed := strings.Replace(string(data), oldCall, cleanCall, 1)
	require.NotEqual(t, string(data), changed)
	previous, err := graph_store.CurrentAnalysisRevision(t.Context(), store)
	require.NoError(t, err)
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
			updated, err := idx.ReindexFilesContext(t.Context(), root, []string{name})
			require.NoError(t, err)
			require.Empty(t, updated.FailedFiles)
			current, err := graph_store.CurrentAnalysisRevision(t.Context(), store)
			require.NoError(t, err)
			require.NotEqual(t, previous.ProjectionRevision, current.ProjectionRevision)
			previous = current
			for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
				query := request
				query.Direction = direction
				if direction == querypolicy.DirectionReverse {
					query.Starts, query.Targets = query.Targets, query.Starts
				}
				result, err := engine.QueryContext(t.Context(), query)
				require.NoError(t, err)
				recordCallableParameterQuery(t, step.name, query, result)
				require.Equal(t, step.found, len(result.Paths) > 0, "%s stale or missing callback path", direction)
			}
		})
	}
}
