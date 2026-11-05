package indexer_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
)

// TestFullValueFlowResourceBaseline measures generated scale without changing the authoritative fixture.
func TestFullValueFlowResourceBaseline(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping scaled SQLite FullValueFlow resource baseline in short mode")
	}
	data, err := os.ReadFile(filepath.Join(otherFixturePath("full-value-flow/go"), "flow.go"))
	require.NoError(t, err)
	for _, copies := range []int{1, 16} {
		t.Run(fmt.Sprint(copies), func(t *testing.T) {
			if runFullValueResourceProcess(t, copies) {
				return
			}
			root := t.TempDir()
			for i := range copies {
				dir := filepath.Join(root, fmt.Sprintf("p%02d", i))
				require.NoError(t, os.MkdirAll(dir, 0700))
				require.NoError(t, os.WriteFile(filepath.Join(dir, "flow.go"), data, 0600))
			}
			path := filepath.Join(t.TempDir(), "graph.sqlite")
			store, err := graph_sqlite.Open(path)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, store.Close()) })
			options := pipeline.FullValueFlowOptions()
			cfg := DefaultConfig()
			cfg.ParserOptions = options
			registry := tsmgr.NewRegistry()
			registry.RegisterAllWithOptions(options)
			idx, err := indexer.New(store, registry, cfg, nil)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, idx.Close()) })
			started := time.Now()
			indexed, err := idx.IndexCtx(t.Context(), root)
			elapsed := time.Since(started)
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles, "%+v", indexed.Errors)
			nodes := graph_testutil.AllNodes(t, t.Context(), store)
			edges := graph_testutil.AllEdges(t, t.Context(), store)
			var source, target *basetypes.Node
			for _, node := range nodes {
				if node.FilePath != "p00/flow.go" {
					continue
				}
				if node.Name == "directInput" {
					source = node
				}
				if node.Name == "directOut" {
					target = node
				}
			}
			require.NotNil(t, source)
			require.NotNil(t, target)
			engine, err := traverse.NewEngine(t.Context(), store)
			require.NoError(t, err)
			req := graphquery.QueryRequest{Starts: []string{source.ID}, Targets: []string{target.ID},
				Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, Budget: querypolicy.Budget{MaxNodes: 256, MaxEdges: 512, MaxDepth: 16, MaxPaths: 32, MaxStates: 1024, MaxFanout: 32, MaxCandidates: 64}}}
			var samples []int64
			for range 30 {
				started = time.Now()
				result, err := engine.QueryContext(t.Context(), req)
				samples = append(samples, time.Since(started).Nanoseconds())
				require.NoError(t, err)
				require.NotEmpty(t, result.Paths)
			}
			sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
			var size int64
			for _, suffix := range []string{"", "-wal", "-shm"} {
				info, err := os.Stat(path + suffix)
				if os.IsNotExist(err) {
					continue
				}
				require.NoError(t, err)
				size += info.Size()
			}
			var memory runtime.MemStats
			runtime.ReadMemStats(&memory)
			row := map[string]any{"copies": copies, "index_ns": elapsed.Nanoseconds(), "nodes": len(nodes), "edges": len(edges), "sqlite_bytes_including_wal": size,
				"query_samples_ns": samples, "p95_ns": samples[28], "heap_alloc_snapshot_bytes": memory.HeapAlloc, "runtime_sys_snapshot_bytes": memory.Sys}
			if runtime.GOOS == "windows" {
				output, err := exec.Command("powershell", "-NoProfile", "-Command", fmt.Sprintf("(Get-Process -Id %d).PeakWorkingSet64", os.Getpid())).Output()
				require.NoError(t, err)
				peak, err := strconv.ParseInt(strings.TrimSpace(string(output)), 10, 64)
				require.NoError(t, err)
				row["process_peak_working_set_bytes"] = peak
			}
			encoded, err := json.Marshal(row)
			require.NoError(t, err)
			t.Logf("FULL_VALUE_RESOURCE=%s", encoded)
			assertFullValueResourceBudget(t, copies, row)
		})
	}
}

const fullValueResourceChild = "MGCODESEC_FULL_VALUE_RESOURCE_CHILD"

// runFullValueResourceProcess measures each scale in a cold process even during a full package run.
func runFullValueResourceProcess(t *testing.T, copies int) bool {
	t.Helper()
	if os.Getenv(fullValueResourceChild) == "1" {
		return false
	}
	executable, err := os.Executable()
	require.NoError(t, err)
	command := exec.CommandContext(t.Context(), executable,
		"-test.run=^TestFullValueFlowResourceBaseline$/^"+strconv.Itoa(copies)+"$", "-test.v", "-test.timeout=15m")
	command.Env = append(os.Environ(), fullValueResourceChild+"=1")
	output, err := command.CombinedOutput()
	t.Log(string(output))
	require.NoError(t, err, "isolated resource workload failed")
	return true
}

// assertFullValueResourceBudget enforces the W02 thresholds frozen before implementation.
func assertFullValueResourceBudget(t *testing.T, copies int, row map[string]any) {
	t.Helper()
	limits := map[int]struct {
		index        time.Duration
		disk, peak   int64
		nodes, edges int
	}{
		1:  {3 * time.Second, 16 << 20, 256 << 20, 145 * 8, 355 * 8},
		16: {15 * time.Second, 160 << 20, 512 << 20, 2275 * 8, 5680 * 8},
	}
	limit, ok := limits[copies]
	require.True(t, ok, "resource scale has no frozen acceptance threshold")
	require.LessOrEqual(t, row["index_ns"].(int64), limit.index.Nanoseconds(), "index time")
	require.LessOrEqual(t, row["p95_ns"].(int64), (20 * time.Millisecond).Nanoseconds(), "direct query p95")
	require.LessOrEqual(t, row["sqlite_bytes_including_wal"].(int64), limit.disk, "SQLite including WAL/SHM")
	require.LessOrEqual(t, row["nodes"].(int), limit.nodes, "node growth")
	require.LessOrEqual(t, row["edges"].(int), limit.edges, "edge growth")
	if peak, ok := row["process_peak_working_set_bytes"].(int64); ok {
		require.LessOrEqual(t, peak, limit.peak, "process peak working set")
	}
}
