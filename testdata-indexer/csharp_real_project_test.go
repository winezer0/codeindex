package testdata_indexer_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/csharp"
)

// TestIndexer_CSharpRealProjectTruth measures reviewed Dapper calls through the existing indexer.
func TestIndexer_CSharpRealProjectTruth(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping pinned real-project indexing and truth evaluation in short mode")
	}
	root := otherFixturePath("lexical-real-projects", "dapper", "Dapper")
	truths := loadSourceProjectTruth(t, "csharp_truth.json", "bd4f75b512de3e00f2c2631d5309961a1ecfea23", "")
	require.Len(t, truths, 35)
	rawCalls := rawSourceProjectCalls(t, root, truths, csharp.NewCSharpExtractor())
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
			if (truth.File == "TableValuedParameter.cs" && truth.Line == 45) || (truth.File == "SqlMapper.TypeDeserializerCache.cs" && (truth.Line == 142 || truth.Line == 151)) {
				require.True(t, got.Status == "confirmed" || got.CandidateHit, "reviewed unknown must retain its exact source target")
			}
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
	t.Logf("CSHARP_REAL_PROJECT_REPORT=%s", report)
	require.Zero(t, counts["wrong_binding"], "confirmed targets must match independent source truth")
	require.Zero(t, counts["missing"], "source calls must not disappear")
	require.Zero(t, counts["declaration_missing"], "reviewed declarations must remain available")
	require.GreaterOrEqual(t, counts["confirmed"], 6, "confirmed recall must not regress")
	require.Equal(t, counts["candidate"], candidateHits, "every retained candidate set must include the reviewed target")
	require.Zero(t, counts["unknown"])
	require.Equal(t, 35, candidateHits+counts["confirmed"], "all reviewed targets must remain reachable")
	require.LessOrEqual(t, extras, 3, "known extra candidate count must not grow")
}
