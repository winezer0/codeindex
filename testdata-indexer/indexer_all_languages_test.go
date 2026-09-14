package testdata_indexer_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
)

type langTestCase struct {
	Name              string
	Dir               string
	Ext               string
	Supported         bool
	UnsupportedReason string
}

const unsupportedExtractorDeferredReason = "extractor support is deferred by the language support policy"

type phaseTimings struct {
	RegisterAll  time.Duration
	TestdataScan time.Duration
	IndexerNew   time.Duration
	IndexCtx     time.Duration
	Finalize     time.Duration
	Total        time.Duration
}

func allLangTestCases() []langTestCase {
	return []langTestCase{
		{Name: "c", Dir: "c", Supported: true},
		{Name: "cpp", Dir: "cpp", Supported: true},
		{Name: "cs", Dir: "cs", Supported: true},
		{Name: "dart", Dir: "dart", Supported: false, UnsupportedReason: unsupportedExtractorDeferredReason},
		{Name: "go", Dir: "go", Supported: true},
		{Name: "groovy", Dir: "groovy", Supported: false, UnsupportedReason: unsupportedExtractorDeferredReason},
		{Name: "java", Dir: "java", Supported: true},
		{Name: "js", Dir: "js", Supported: true},
		{Name: "kotlin", Dir: "kotlin", Supported: true},
		{Name: "php", Dir: "php", Supported: true},
		{Name: "python", Dir: "python", Supported: true},
		{Name: "ruby", Dir: "ruby", Supported: false, UnsupportedReason: unsupportedExtractorDeferredReason},
		{Name: "rust", Dir: "rust", Supported: true},
		{Name: "scala", Dir: "scala", Supported: false, UnsupportedReason: unsupportedExtractorDeferredReason},
		{Name: "ts", Dir: "ts", Supported: true},
	}
}

// TestUnsupportedLanguagePolicy 验证长期延期语言集合及原因保持稳定，入参为测试上下文，返回值为空。
func TestUnsupportedLanguagePolicy(t *testing.T) {
	var names []string
	for _, testCase := range allLangTestCases() {
		if testCase.Supported {
			continue
		}
		names = append(names, testCase.Name)
		require.Equal(t, unsupportedExtractorDeferredReason, testCase.UnsupportedReason)
	}
	require.Equal(t, []string{"dart", "groovy", "ruby", "scala"}, names)
}
func indexerRun(t *testing.T, absRoot string) (
	allEdges []*basetypes.Edge,
	allNodes []*basetypes.Node,
	fileCount, nodeCount, edgeCount int,
	failedFiles, skippedFiles int,
	timings phaseTimings,
) {
	return indexerRunWithConfig(t, absRoot, newTestdataIndexerConfig())
}

func indexerRunWithConfig(t *testing.T, absRoot string, cfg indexer.IndexConfig) (
	allEdges []*basetypes.Edge,
	allNodes []*basetypes.Node,
	fileCount, nodeCount, edgeCount int,
	failedFiles, skippedFiles int,
	timings phaseTimings,
) {
	t.Helper()
	totalStart := time.Now()
	g := graph_memory.New()
	logger, logs := newObservedLogger()
	registerStart := time.Now()
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()
	timings.RegisterAll = time.Since(registerStart)
	scanStart := time.Now()
	scannedFiles, err := scanVisibleFiles(absRoot)
	require.NoError(t, err)
	timings.TestdataScan = time.Since(scanStart)
	indexerStart := time.Now()
	idx, err := indexer.New(g, reg, cfg, logger)
	require.NoError(t, err)
	timings.IndexerNew = time.Since(indexerStart)
	defer func() {
		closeStart := time.Now()
		_ = idx.Close()
		timings.Finalize += time.Since(closeStart)
	}()
	indexStart := time.Now()
	res, err := idx.IndexCtx(t.Context(), absRoot)
	require.NoError(t, err)
	require.NotNil(t, res)
	timings.IndexCtx = time.Since(indexStart)
	finalizeStart := time.Now()
	if !cfg.EnableSemanticPhase {
		requireSemanticEnrichmentNotCompleted(t, logs)
	}
	timings.Finalize += time.Since(finalizeStart)
	timings.Total = time.Since(totalStart)
	t.Logf("phase=register_all elapsed=%s", timings.RegisterAll)
	t.Logf("phase=testdata_scan elapsed=%s files=%d", timings.TestdataScan, len(scannedFiles))
	t.Logf("phase=indexer_new elapsed=%s", timings.IndexerNew)
	t.Logf("phase=index_ctx elapsed=%s result_files=%d result_nodes=%d result_edges=%d failed=%d skipped=%d", timings.IndexCtx, res.FileCount, res.NodeCount, res.EdgeCount, len(res.FailedFiles), res.SkippedFiles)
	if len(res.Errors) > 0 {
		t.Logf("index_errors=%v", res.Errors)
	}
	t.Logf("phase=finalize elapsed=%s", timings.Finalize)
	t.Logf("phase=total elapsed=%s", timings.Total)
	return graph_testutil.AllEdges(t, context.Background(), idx.Graph()), graph_testutil.AllNodes(t, context.Background(), idx.Graph()), res.FileCount, res.NodeCount, res.EdgeCount, len(res.FailedFiles), res.SkippedFiles, timings
}
func scanVisibleFiles(absRoot string) ([]string, error) {
	files := make([]string, 0, 32)
	err := filepath.WalkDir(absRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}
func classifyEdges(edges []*basetypes.Edge) map[string][]*basetypes.Edge {
	out := make(map[string][]*basetypes.Edge)
	for _, e := range edges {
		kind := string(e.Kind)
		out[kind] = append(out[kind], e)
	}
	return out
}
func edgeTargetResolved(e *basetypes.Edge) bool {
	if e == nil {
		return false
	}
	return !strings.HasPrefix(e.To, basetypes.UnresolvedNodePrefix)
}
func TestEdgeTargetResolved(t *testing.T) {
	unresolvedID := basetypes.ToNode{
		NodeKind:   basetypes.KindMethod,
		Name:       "run",
		IsResolved: false,
	}.ToNodeID()
	resolvedID := basetypes.ToNode{
		NodeKind:   basetypes.KindMethod,
		Name:       "run",
		FilePath:   "service.php",
		StartLine:  10,
		StartCol:   1,
		IsResolved: true,
	}.ToNodeID()
	cases := []struct {
		name string
		edge *basetypes.Edge
		want bool
	}{
		{name: "nil edge", edge: nil, want: false},
		{name: "canonical unresolved target", edge: &basetypes.Edge{To: unresolvedID}, want: false},
		{name: "canonical resolved target", edge: &basetypes.Edge{To: resolvedID}, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := edgeTargetResolved(tc.edge); got != tc.want {
				t.Fatalf("edgeTargetResolved() = %t, want %t", got, tc.want)
			}
		})
	}
}

type edgeRecord struct {
	From       string         `json:"from"`
	Kind       string         `json:"kind"`
	To         string         `json:"to"`
	FilePath   string         `json:"filePath"`
	Line       int            `json:"line"`
	Resolved   bool           `json:"resolved"`
	Origin     string         `json:"origin"`
	Confidence float64        `json:"confidence"`
	Meta       map[string]any `json:"meta,omitempty"`
}
type nodeRecord struct {
	ID       string         `json:"id"`
	Kind     string         `json:"kind"`
	FilePath string         `json:"filePath,omitempty"`
	Name     string         `json:"name,omitempty"`
	Meta     map[string]any `json:"meta,omitempty"`
}
type kindStat struct {
	Kind       string `json:"kind"`
	Total      int    `json:"total"`
	Resolved   int    `json:"resolved"`
	Unresolved int    `json:"unresolved"`
}
type indexResult struct {
	Language          string       `json:"language"`
	Supported         bool         `json:"supported"`
	UnsupportedReason string       `json:"unsupportedReason,omitempty"`
	FileCount         int          `json:"fileCount"`
	NodeCount         int          `json:"nodeCount"`
	EdgeCount         int          `json:"edgeCount"`
	FailedFiles       int          `json:"failedFiles"`
	SkippedFiles      int          `json:"skippedFiles"`
	TotalEdges        int          `json:"totalEdges"`
	TotalNodes        int          `json:"totalNodes"`
	EdgeStats         []kindStat   `json:"edgeStats"`
	EdgeDetails       []edgeRecord `json:"edgeDetails,omitempty"`
	NodeDetails       []nodeRecord `json:"nodeDetails,omitempty"`
}

func edgesToRecords(edges []*basetypes.Edge) []edgeRecord {
	out := make([]edgeRecord, 0, len(edges))
	for _, e := range edges {
		if e == nil {
			continue
		}
		out = append(out, edgeRecord{
			From:       e.From,
			Kind:       string(e.Kind),
			To:         e.To,
			FilePath:   e.SourceFile,
			Line:       e.Line,
			Resolved:   edgeTargetResolved(e),
			Origin:     string(e.Origin),
			Confidence: basetypes.OriginScore(e.Origin),
			Meta:       e.Meta,
		})
	}
	return out
}
func nodesToRecords(nodes []*basetypes.Node) []nodeRecord {
	out := make([]nodeRecord, 0, len(nodes))
	for _, n := range nodes {
		if n == nil {
			continue
		}
		out = append(out, nodeRecord{
			ID:       n.ID,
			Kind:     string(n.Kind),
			FilePath: n.FilePath,
			Name:     n.Name,
			Meta:     n.Meta,
		})
	}
	return out
}
func computeEdgeStats(edges []*basetypes.Edge) []kindStat {
	byKind := classifyEdges(edges)
	kinds := make([]string, 0, len(byKind))
	for k := range byKind {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	stats := make([]kindStat, 0, len(kinds))
	for _, kind := range kinds {
		es := byKind[kind]
		resolved := 0
		for _, e := range es {
			if edgeTargetResolved(e) {
				resolved++
			}
		}
		stats = append(stats, kindStat{
			Kind:       kind,
			Total:      len(es),
			Resolved:   resolved,
			Unresolved: len(es) - resolved,
		})
	}
	return stats
}
func assertLanguageSupportStatus(t *testing.T, tc langTestCase, absRoot string, fileCount, nodeCount, edgeCount int) {
	t.Helper()
	visibleFiles, err := scanVisibleFiles(absRoot)
	require.NoError(t, err)
	require.NotEmpty(t, visibleFiles, "testdata directory should contain files")
	if !tc.Supported {
		require.Zero(t, fileCount, "unsupported language must not be counted as indexed files")
		require.Zero(t, nodeCount, "unsupported language must not report covered nodes")
		require.Zero(t, edgeCount, "unsupported language must not report covered edges")
		return
	}
	require.Greater(t, fileCount, 0, "supported language must index files")
	require.Greater(t, nodeCount, 0, "supported language must emit nodes")
	require.Greater(t, edgeCount, 0, "supported language must emit edges")
}
func TestIndexer_AllLanguages(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping all-language indexer fixture in short mode")
	}
	repoRoot, err := filepath.Abs(filepath.Join(".."))
	require.NoError(t, err)
	outDir := filepath.Join(repoRoot, "testdata-indexer-results")
	require.NoError(t, os.MkdirAll(outDir, 0o755))
	for _, tc := range allLangTestCases() {
		t.Run(tc.Name, func(t *testing.T) {
			langStart := time.Now()
			absRoot := easyFixturePath(tc.Dir)
			edges, nodes, fileCount, nodeCount, edgeCount, failedFiles, skippedFiles, timings := indexerRun(t, absRoot)
			assertLanguageSupportStatus(t, tc, absRoot, fileCount, nodeCount, edgeCount)
			result := indexResult{
				Language:          tc.Name,
				Supported:         tc.Supported,
				UnsupportedReason: tc.UnsupportedReason,
				FileCount:         fileCount,
				NodeCount:         nodeCount,
				EdgeCount:         edgeCount,
				FailedFiles:       failedFiles,
				SkippedFiles:      skippedFiles,
				TotalEdges:        len(edges),
				TotalNodes:        len(nodes),
				EdgeStats:         computeEdgeStats(edges),
				EdgeDetails:       edgesToRecords(edges),
				NodeDetails:       nodesToRecords(nodes),
			}
			raw, err := json.MarshalIndent(result, "", "  ")
			require.NoError(t, err)
			writeStart := time.Now()
			outPath := filepath.Join(outDir, fmt.Sprintf("testdata-%s-indexer-result.json", tc.Name))
			require.NoError(t, os.WriteFile(outPath, raw, 0o644))
			writeElapsed := time.Since(writeStart)
			langElapsed := time.Since(langStart)
			t.Logf("phase=report_write elapsed=%s path=%s", writeElapsed, outPath)
			t.Logf("language=%s total_elapsed=%s files=%d nodes=%d edges=%d failed=%d skipped=%d register_all=%s testdata_scan=%s indexer_new=%s index_ctx=%s finalize=%s", tc.Name, langElapsed, fileCount, nodeCount, edgeCount, failedFiles, skippedFiles, timings.RegisterAll, timings.TestdataScan, timings.IndexerNew, timings.IndexCtx, timings.Finalize)
		})
	}
}
