package testdata_indexer_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/codeindex/resolver/calltarget"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
)

type realProjectCase struct {
	language, directory, commit, prefix string
	includeTests                        bool
}

// realProjectCases identifies the same frozen roots and configurations as the directed baselines.
func realProjectCases() []realProjectCase {
	return []realProjectCase{
		{"java", "commons-cli", "698b238276c0e22e97e4aec703a0b00201d29666", commonsCLIJavaPath, false},
		{"csharp", "dapper/Dapper", "bd4f75b512de3e00f2c2631d5309961a1ecfea23", "", false},
		{"rust", "anyhow", "48be1caa24fa65467aaa8071eb698542e4fa1d43", "", false},
		{"php", "psr-log", "f16e1d5863e37f8d8c2a01719f5b34baa2b714d3", "", false},
		{"c", "tinycthread", "8d1608be0e9b47d7d80c1ce28efa5608da5fd1b5", "", true},
		{"cpp", "tinyxml2", "321ea883b7190d4e85cae5512a12e5eaa8f8731f", "", false},
	}
}

// TestRealProjectLifecycle compares reviewed identities across persistence and repeated processing.
func TestRealProjectLifecycle(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping six pinned project storage and cost evaluation in short mode")
	}
	for _, spec := range realProjectCases() {
		t.Run(spec.language, func(t *testing.T) { runRealProjectLifecycle(t, spec) })
	}
}

// runRealProjectLifecycle reuses the source truth evaluator and existing resolver lifecycle APIs.
func runRealProjectLifecycle(t *testing.T, spec realProjectCase) {
	fixtureStarted := time.Now()
	root, err := filepath.Abs(isolatedRealProject(t, spec.directory))
	require.NoError(t, err)
	truths := loadSourceProjectTruth(t, spec.language+"_truth.json", spec.commit, spec.prefix)
	logRealProjectLifecyclePhase(t, "fixture_prepare", time.Since(fixtureStarted))
	var baseline string
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			phaseStarted := time.Now()
			var store graph_store.ContextGraphWriter = graph_memory.New()
			dbPath := filepath.Join(t.TempDir(), "project.sqlite")
			if backend == "sqlite" {
				db, err := graph_sqlite.Open(dbPath)
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, db.Close()) })
				store = db
			}
			logRealProjectLifecyclePhase(t, "backend_initialize", time.Since(phaseStarted))
			phaseStarted = time.Now()
			reg := tsmgr.NewRegistry()
			reg.RegisterAll()
			cfg := newTestdataIndexerConfig()
			cfg.ExcludeTests = !spec.includeTests
			idx, err := indexer.New(store, reg, cfg, nil)
			require.NoError(t, err)
			logRealProjectLifecyclePhase(t, "indexer_initialize", time.Since(phaseStarted))
			t.Cleanup(func() { require.NoError(t, idx.Close()) })
			started := time.Now()
			stopSampling := startProjectHeapSampling()
			result, err := idx.IndexCtx(t.Context(), root)
			peakHeap := stopSampling()
			require.NoError(t, err)
			require.Empty(t, result.FailedFiles)
			initialDuration := time.Since(started)
			initialSeconds := initialDuration.Seconds()
			logRealProjectLifecyclePhase(t, "initial_index", initialDuration)
			phaseStarted = time.Now()
			got := realProjectTruthSnapshot(t, root, truths, store)
			if baseline == "" {
				baseline = got
			}
			require.Equal(t, baseline, got)
			logRealProjectLifecyclePhase(t, "initial_truth_snapshot", time.Since(phaseStarted))
			started = time.Now()
			var resolveDuration, repeatSnapshotDuration time.Duration
			for range 2 {
				phaseStarted = time.Now()
				_, err = calltarget.New(store).ResolveAllResult(t.Context())
				require.NoError(t, err)
				resolveDuration += time.Since(phaseStarted)
				phaseStarted = time.Now()
				require.Equal(t, baseline, realProjectTruthSnapshot(t, root, truths, store))
				repeatSnapshotDuration += time.Since(phaseStarted)
			}
			repeatDuration := time.Since(started)
			repeatSeconds := repeatDuration.Seconds()
			logRealProjectLifecyclePhase(t, "repeat_resolve", resolveDuration)
			logRealProjectLifecyclePhase(t, "repeat_truth_snapshots", repeatSnapshotDuration)
			logRealProjectLifecyclePhase(t, "repeat_total", repeatDuration)
			started = time.Now()
			phaseStarted = time.Now()
			_, err = idx.ReindexFilesContext(t.Context(), root, []string{truths[0].File})
			require.NoError(t, err)
			incrementalReindexDuration := time.Since(phaseStarted)
			phaseStarted = time.Now()
			require.Equal(t, baseline, realProjectTruthSnapshot(t, root, truths, store))
			incrementalSnapshotDuration := time.Since(phaseStarted)
			incrementalDuration := time.Since(started)
			incrementalSeconds := incrementalDuration.Seconds()
			logRealProjectLifecyclePhase(t, "incremental_reindex", incrementalReindexDuration)
			logRealProjectLifecyclePhase(t, "incremental_truth_snapshot", incrementalSnapshotDuration)
			logRealProjectLifecyclePhase(t, "incremental_total", incrementalDuration)
			phaseStarted = time.Now()
			edges := graph_testutil.AllEdges(t, t.Context(), store)
			logRealProjectLifecyclePhase(t, "edge_read", time.Since(phaseStarted))
			var memory runtime.MemStats
			runtime.ReadMemStats(&memory)
			var databaseBytes int64
			if backend == "sqlite" {
				phaseStarted = time.Now()
				require.NoError(t, idx.Close())
				require.NoError(t, store.(interface{ Close() error }).Close())
				logRealProjectLifecyclePhase(t, "sqlite_close", time.Since(phaseStarted))
				phaseStarted = time.Now()
				stat, err := os.Stat(dbPath)
				require.NoError(t, err)
				databaseBytes = stat.Size()
				logRealProjectLifecyclePhase(t, "sqlite_stat", time.Since(phaseStarted))
				phaseStarted = time.Now()
				db, err := graph_sqlite.Open(dbPath)
				require.NoError(t, err)
				logRealProjectLifecyclePhase(t, "sqlite_reopen", time.Since(phaseStarted))
				t.Cleanup(func() { require.NoError(t, db.Close()) })
				phaseStarted = time.Now()
				require.Equal(t, baseline, realProjectTruthSnapshot(t, root, truths, db))
				logRealProjectLifecyclePhase(t, "sqlite_reopen_snapshot", time.Since(phaseStarted))
			}
			timingReport, err := json.Marshal(map[string]any{"language": spec.language, "backend": backend, "initial_index_seconds": initialSeconds, "repeat_resolve_seconds": repeatSeconds, "unchanged_file_reindex_seconds": incrementalSeconds, "database_bytes": databaseBytes, "sampled_go_heap_peak_bytes": peakHeap})
			require.NoError(t, err)
			t.Logf("REAL_PROJECT_LIFECYCLE_TIMING=%s", timingReport)
			report, err := json.Marshal(map[string]any{"language": spec.language, "backend": backend, "initial_seconds": initialSeconds, "repeat_resolve_seconds": repeatSeconds, "unchanged_file_reindex_seconds": incrementalSeconds, "database_bytes": databaseBytes, "sampled_go_heap_peak_bytes": peakHeap, "heap_alloc_after_bytes": memory.HeapAlloc, "go_runtime_sys_after_bytes": memory.Sys, "resolution": resolver.SummarizeResolutionMetrics(edges, 0)})
			require.NoError(t, err)
			t.Logf("REAL_PROJECT_LIFECYCLE=%s", report)
		})
	}
}

func logRealProjectLifecyclePhase(t *testing.T, phase string, elapsed time.Duration) {
	t.Helper()
	if os.Getenv("MGCODESEC_TEST_TIMINGS") == "1" {
		t.Logf("INDEXER_TEST_PHASE phase=%s elapsed_ms=%d", phase, elapsed.Milliseconds())
	}
}

// startProjectHeapSampling measures a ten-millisecond sampled Go heap high-water mark, excluding native allocations.
func startProjectHeapSampling() func() uint64 {
	done, result := make(chan struct{}), make(chan uint64)
	go func() {
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		var peak uint64
		for {
			var memory runtime.MemStats
			runtime.ReadMemStats(&memory)
			if memory.HeapAlloc > peak {
				peak = memory.HeapAlloc
			}
			select {
			case <-done:
				result <- peak
				return
			case <-ticker.C:
			}
		}
	}()
	return func() uint64 { close(done); return <-result }
}

// realProjectTruthSnapshot compares full reviewed observations without converting candidates into confirmations.
func realProjectTruthSnapshot(t *testing.T, root string, truths []sourceProjectCall, store graph_store.ContextGraphWriter) string {
	nodes := graph_testutil.AllNodes(t, t.Context(), store)
	edges := graph_testutil.AllEdges(t, t.Context(), store)
	byID := make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		byID[node.ID] = node
	}
	if filepath.Base(root) == "tinyxml2" {
		assertCppNominalCandidates(t, edges, byID)
	}
	observations := make([]sourceProjectObservation, 0, len(truths))
	var identities []string
	for _, truth := range truths {
		observations = append(observations, evaluateSourceProjectCall(t, root, truth, edges, byID))
		key := sourceProjectCallKey(t, root, truth)
		for _, edge := range edges {
			if edge.Kind != basetypes.EdgeCalls || fmt.Sprintf("%s:%d:%d", edge.SourceFile, edge.Line, edge.SourceCol) != key {
				continue
			}
			candidates, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
			require.NoError(t, err)
			wire, err := json.Marshal(candidates)
			require.NoError(t, err)
			identities = append(identities, basetypes.StableEdgeSignature(edge)+string(wire))
		}
	}
	sort.Strings(identities)
	wire, err := json.Marshal(observations)
	require.NoError(t, err)
	return string(wire) + strings.Join(identities, "\n")
}
