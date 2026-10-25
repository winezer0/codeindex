package testdata_indexer_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/c_lang"
	"github.com/winezer0/parser/languages/cpp"
	"github.com/winezer0/parser/languages/php"
)

type sourceBaselineReport struct {
	Counts        map[string]int             `json:"counts"`
	CandidateHits int                        `json:"candidate_hits"`
	Extras        int                        `json:"extra_candidates"`
	TruthSites    int                        `json:"truth_sites"`
	Files         int                        `json:"files"`
	Skipped       int                        `json:"skipped"`
	IndexSeconds  float64                    `json:"index_seconds"`
	Resolution    resolver.ResolutionMetrics `json:"resolution"`
}

// runSourceBaseline reuses the source-position evaluator for each frozen project.
func runSourceBaseline(t *testing.T, root string, truths []sourceProjectCall, extractor basetypes.Extractor, includeTests bool) sourceBaselineReport {
	t.Helper()
	raw := rawSourceProjectCalls(t, root, truths, extractor)
	cfg := newTestdataIndexerConfig()
	cfg.ExcludeTests = !includeTests
	edges, nodes, files, _, _, failed, skipped, timings := indexerRunWithConfig(t, root, cfg)
	require.Zero(t, failed)
	byID := make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		byID[node.ID] = node
	}
	report := sourceBaselineReport{Counts: map[string]int{}, TruthSites: len(truths), Files: files, Skipped: skipped, IndexSeconds: timings.IndexCtx.Seconds(), Resolution: resolver.SummarizeResolutionMetrics(edges, 0)}
	for _, truth := range truths {
		t.Run(fmt.Sprintf("%s:%d:%s", truth.File, truth.Line, truth.TargetName), func(t *testing.T) {
			got := evaluateSourceProjectCall(t, root, truth, edges, byID)
			report.Counts[got.Status]++
			if got.CandidateHit {
				report.CandidateHits++
			}
			report.Extras += got.ExtraCandidates
			require.True(t, raw[sourceProjectCallKey(t, root, truth)+":"+truth.TargetName], "source call missing before resolver")
		})
	}
	return report
}

// TestIndexer_RemainingRealProjectTruth measures independently reviewed C, C++ and PHP calls.
func TestIndexer_RemainingRealProjectTruth(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping pinned real-project indexing and truth evaluation in short mode")
	}
	for _, spec := range []struct {
		language, directory, commit string
		extractor                   basetypes.Extractor
		includeTests                bool
	}{
		{"php", "psr-log", "f16e1d5863e37f8d8c2a01719f5b34baa2b714d3", php.NewPHPExtractor(), false},
		{"c", "tinycthread", "8d1608be0e9b47d7d80c1ce28efa5608da5fd1b5", c_lang.NewCExtractor(), true},
		{"cpp", "tinyxml2", "321ea883b7190d4e85cae5512a12e5eaa8f8731f", cpp.NewCppExtractor(), false},
	} {
		t.Run(spec.language, func(t *testing.T) {
			truths := loadSourceProjectTruth(t, spec.language+"_truth.json", spec.commit, "")
			report := runSourceBaseline(t, otherFixturePath("lexical-real-projects", spec.directory), truths, spec.extractor, spec.includeTests)
			encoded, err := json.Marshal(report)
			require.NoError(t, err)
			t.Logf("SOURCE_BASELINE_REPORT language=%s report=%s", spec.language, encoded)
			require.Zero(t, report.Counts["wrong_binding"])
			require.Zero(t, report.Counts["missing"])
			expectedSites := map[string]int{"php": 8, "c": 34, "cpp": 32}
			minimumHits := map[string]int{"php": 8, "c": 34, "cpp": 15}
			maximumDeclarationGaps := map[string]int{"php": 0, "c": 0, "cpp": 15}
			require.Equal(t, expectedSites[spec.language], report.TruthSites)
			require.GreaterOrEqual(t, report.CandidateHits+report.Counts["confirmed"], minimumHits[spec.language])
			require.LessOrEqual(t, report.Counts["declaration_missing"], maximumDeclarationGaps[spec.language])
			require.Equal(t, report.Counts["candidate"], report.CandidateHits)
		})
	}
}
