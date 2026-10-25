package testdata_indexer_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/rust"
)

// TestIndexer_RustRealProjectTruth measures source-reviewed anyhow calls without macro expansion.
func TestIndexer_RustRealProjectTruth(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping pinned real-project indexing and truth evaluation in short mode")
	}
	root := otherFixturePath("lexical-real-projects", "anyhow")
	truths := loadSourceProjectTruth(t, "rust_truth.json", "48be1caa24fa65467aaa8071eb698542e4fa1d43", "")
	require.Len(t, truths, 34)
	rawCalls := rawSourceProjectCalls(t, root, truths, rust.NewRustExtractor())
	cfg := newTestdataIndexerConfig()
	cfg.ExcludeTests = true
	edges, nodes, files, _, _, failed, skipped, timings := indexerRunWithConfig(t, root, cfg)
	require.Zero(t, failed)
	byID := make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		byID[node.ID] = node
	}
	counts := map[string]int{}
	candidateHits, extras := 0, 0
	for _, truth := range truths {
		t.Run(fmt.Sprintf("%s:%d:%s", truth.File, truth.Line, truth.TargetName), func(t *testing.T) {
			got := evaluateSourceProjectCall(t, root, truth, edges, byID)
			counts[got.Status]++
			if got.CandidateHit {
				candidateHits++
			}
			extras += got.ExtraCandidates
			require.True(t, rawCalls[sourceProjectCallKey(t, root, truth)+":"+truth.TargetName], "source call missing before resolver")
		})
	}
	report, err := json.Marshal(map[string]any{
		"truth_sites": len(truths), "counts": counts, "candidate_hits": candidateHits,
		"extra_candidates": extras, "resolution": resolver.SummarizeResolutionMetrics(edges, 0),
		"files": files, "failed": failed, "skipped": skipped, "index_seconds": timings.IndexCtx.Seconds(),
	})
	require.NoError(t, err)
	t.Logf("RUST_REAL_PROJECT_REPORT=%s", report)
	require.Zero(t, counts["wrong_binding"], "confirmed targets must match independent source truth")
	require.Zero(t, counts["missing"], "source calls must not disappear")
	require.Zero(t, counts["declaration_missing"], "reviewed declarations must remain available")
	require.GreaterOrEqual(t, counts["confirmed"], 14, "confirmed recall must not regress")
	require.Equal(t, counts["candidate"], candidateHits, "every retained candidate set must include the reviewed target")
	require.Equal(t, len(truths), counts["confirmed"]+candidateHits, "all reviewed targets must remain reachable")
	require.LessOrEqual(t, extras, 5, "known extra candidate count must not grow")
}
