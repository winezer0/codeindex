package indexer_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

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

type fullValueBaselineCase struct {
	TargetLine int    `json:"target_line"`
	Name       string `json:"name"`
	Source     string `json:"source"`
	Target     string `json:"target"`
	Expected   string `json:"expected"`
	SourceSlot int    `json:"source_slot"`
	TargetSlot int    `json:"target_slot"`
}

// TestFullValueFlowSourceBaseline records current behavior without treating target labels as passing assertions.
func TestFullValueFlowSourceBaseline(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real source multi-backend FullValueFlow baseline in short mode")
	}
	root := otherFixturePath("full-value-flow/go")
	data, err := os.ReadFile(filepath.Join(root, "cases.json"))
	require.NoError(t, err)
	var cases []fullValueBaselineCase
	require.NoError(t, json.Unmarshal(data, &cases))
	require.NotEmpty(t, cases)
	for _, full := range []bool{false, true} {
		mode := "base"
		options := pipeline.DefaultExtractOptions()
		options.DisabledStages = map[pipeline.StageID]bool{pipeline.StageFullValueFlow: true}
		if full {
			mode, options = "full", pipeline.FullValueFlowOptions()
		}
		for _, backend := range []string{"memory", "sqlite"} {
			t.Run(mode+"/"+backend, func(t *testing.T) {
				store := routeRegistrationStore(t, backend)
				cfg := DefaultConfig()
				cfg.ParserOptions = options
				registry := tsmgr.NewRegistry()
				registry.RegisterAllWithOptions(options)
				idx, err := indexer.New(store, registry, cfg, nil)
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, idx.Close()) })
				started := time.Now()
				indexed, err := idx.IndexCtx(t.Context(), root)
				require.NoError(t, err)
				require.Empty(t, indexed.FailedFiles, "index errors: %+v", indexed.Errors)
				indexElapsed := time.Since(started)
				revision, err := graph_store.CurrentAnalysisRevision(t.Context(), store)
				require.NoError(t, err)
				t.Logf("BASELINE_INDEX mode=%s backend=%s elapsed=%s revision=%+v", mode, backend, indexElapsed, revision)
				nodes := graph_testutil.AllNodes(t, t.Context(), store)
				nodesJSON, err := json.Marshal(nodes)
				require.NoError(t, err)
				t.Logf("FULL_VALUE_NODES mode=%s backend=%s nodes=%s", mode, backend, nodesJSON)
				edgesJSON, err := json.Marshal(graph_testutil.AllEdges(t, t.Context(), store))
				require.NoError(t, err)
				t.Logf("FULL_VALUE_GRAPH mode=%s backend=%s edges=%s", mode, backend, edgesJSON)
				engine, err := traverse.NewEngine(t.Context(), store)
				require.NoError(t, err)
				var warmSamples []int64
				for _, sample := range cases {
					source, target := fullValueBaselineEndpoints(t, nodes, sample)
					for _, reverse := range []bool{false, true} {
						request := graphquery.QueryRequest{Starts: []string{source.ID}, Targets: []string{target.ID}, Direction: querypolicy.DirectionForward,
							Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true,
								Scope:  querypolicy.GraphScope{WorkspaceID: source.WorkspaceID, RepoPrefix: source.RepoPrefix, ProjectID: source.ProjectID, ScopeID: source.ScopeID},
								Budget: querypolicy.Budget{MaxNodes: 256, MaxEdges: 512, MaxDepth: 16, MaxPaths: 32, MaxStates: 1024, MaxFanout: 32, MaxCandidates: 64}}}
						if reverse {
							request.Starts, request.Targets, request.Direction = request.Targets, request.Starts, querypolicy.DirectionReverse
						}
						started = time.Now()
						result, err := engine.QueryContext(t.Context(), request)
						require.NoError(t, err)
						if full {
							assertFullValueGoLocationRegression(t, sample, result)
						}
						elapsed := time.Since(started)
						warm := make([]int64, 5)
						for i := range warm {
							started = time.Now()
							checked, err := engine.QueryContext(t.Context(), request)
							warm[i] = time.Since(started).Nanoseconds()
							require.NoError(t, err)
							require.Equal(t, fullValueBaselineSignatures(result), fullValueBaselineSignatures(checked))
						}
						warmSamples = append(warmSamples, warm...)
						row := map[string]any{"case": sample, "mode": mode, "backend": backend, "request": request, "source": source, "target": target, "revision": revision,
							"result": result, "signatures": fullValueBaselineSignatures(result), "elapsed_ns": elapsed.Nanoseconds(), "warm_ns": warm}
						encoded, err := json.Marshal(row)
						require.NoError(t, err)
						t.Logf("FULL_VALUE_BASELINE=%s", encoded)
					}
				}
				assertFullValueWarmBudget(t, backend, warmSamples)
			})
		}
	}
}

// assertFullValueWarmBudget enforces the separately frozen backend p95 thresholds.
func assertFullValueWarmBudget(t *testing.T, backend string, samples []int64) {
	t.Helper()
	require.NotEmpty(t, samples)
	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	p95 := samples[(len(samples)*95+99)/100-1]
	limit := 10 * time.Millisecond
	if backend == "sqlite" {
		limit = 30 * time.Millisecond
	}
	t.Logf("FULL_VALUE_WARM backend=%s samples=%d p95_ns=%d limit_ns=%d", backend, len(samples), p95, limit.Nanoseconds())
	require.LessOrEqual(t, p95, limit.Nanoseconds(), "frozen warm-query p95 threshold")
}

// fullValueBaselineEndpoints requires unique real source and result nodes before querying.
func fullValueBaselineEndpoints(t *testing.T, nodes []*basetypes.Node, sample fullValueBaselineCase) (*basetypes.Node, *basetypes.Node) {
	t.Helper()
	var sources, targets []*basetypes.Node
	for _, node := range nodes {
		if node.Name == sample.Source && node.Kind == basetypes.KindParam {
			sources = append(sources, node)
		}
		if node.Name == sample.Target && node.Kind == basetypes.KindLocal && node.StartLine == sample.TargetLine {
			targets = append(targets, node)
		}
	}
	require.Len(t, sources, 1, "source selector %s", sample.Source)
	require.Len(t, targets, 1, "target selector %s", sample.Target)
	return sources[0], targets[0]
}

// fullValueBaselineSignatures preserves full stable edge identity and path resolution state.
func fullValueBaselineSignatures(result graphquery.QueryResult) []string {
	var signatures []string
	for _, path := range result.Paths {
		parts := []string{string(path.State)}
		for _, edge := range path.Edges {
			parts = append(parts, basetypes.StableEdgeSignature(edge))
		}
		hash := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
		signatures = append(signatures, hex.EncodeToString(hash[:]))
	}
	sort.Strings(signatures)
	return signatures
}
