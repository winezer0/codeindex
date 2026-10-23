package testdata_indexer_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/dynamicdispatch"
)

type dynamicEvaluationCase struct {
	Name                   string
	Dir                    string
	MinResolvedEdges       int
	MinResolutionCoverage  float64
	ExpectedDynamicEdges   int
	ExpectedUnknownKeys    int
	ExpectedBoundaryEdges  int
	ExpectedCandidateEdges int
	ExpectedCandidateTotal int
}
type dynamicEvaluationEdge struct {
	FilePath       string `json:"file_path"`
	Line           int    `json:"line"`
	Mechanism      string `json:"mechanism"`
	Key            string `json:"key,omitempty"`
	KeyKind        string `json:"key_kind"`
	Target         string `json:"target"`
	Resolved       bool   `json:"resolved"`
	CandidateCount int    `json:"candidate_count"`
}
type dynamicEvaluationResult struct {
	Name                 string                           `json:"name"`
	Dir                  string                           `json:"dir"`
	FileCount            int                              `json:"file_count"`
	NodeCount            int                              `json:"node_count"`
	EdgeCount            int                              `json:"edge_count"`
	FailedFiles          int                              `json:"failed_files"`
	SkippedFiles         int                              `json:"skipped_files"`
	Dynamic              basetypes.DynamicDispatchMetrics `json:"dynamic"`
	ResolvedDynamicEdges int                              `json:"resolved_dynamic_edges"`
	CandidateBackedEdges int                              `json:"candidate_backed_edges"`
	CandidateTotal       int                              `json:"candidate_total"`
	BoundaryEdges        int                              `json:"boundary_edges"`
	ResolvedEdges        int                              `json:"resolved_edges"`
	ResolutionTotal      int                              `json:"resolution_total"`
	ResolutionCoverage   float64                          `json:"resolution_coverage"`
	Resolution           resolver.ResolutionMetrics       `json:"resolution"`
	DynamicEdges         []dynamicEvaluationEdge          `json:"dynamic_edges,omitempty"`
}

func dynamicEvaluationCases() []dynamicEvaluationCase {
	return []dynamicEvaluationCase{
		{Name: "c", Dir: "c"},
		{Name: "cpp", Dir: "cpp"},
		{Name: "cs", Dir: "cs"},
		{Name: "go", Dir: "go"},
		{Name: "java", Dir: "java"},
		{Name: "js", Dir: "js"},
		{Name: "kotlin", Dir: "kotlin"},
		{Name: "php", Dir: "php"},
		{Name: "python", Dir: "python"},
		{Name: "rust", Dir: "rust"},
		{Name: "ts", Dir: "ts"},
		// Unknown inherited value members prevent classifying the two Class.forName calls as reflection.
		{Name: "java-reflection-project", Dir: "Java_Vuln_Demo/DeserializationDemo/src/main/java", ExpectedDynamicEdges: 4, ExpectedBoundaryEdges: 4},
		{Name: "go-sec-code", Dir: "go-sec-code", MinResolvedEdges: 1115, MinResolutionCoverage: 91},
		{Name: "dvwa", Dir: "dvwa", ExpectedDynamicEdges: 15, ExpectedUnknownKeys: 13, ExpectedBoundaryEdges: 15},
		{Name: "ts-backend", Dir: "ts-backend", ExpectedDynamicEdges: 1, ExpectedBoundaryEdges: 0, ExpectedCandidateEdges: 1, ExpectedCandidateTotal: 2},
		{Name: "ts-import-dispatch", Dir: "ts-import-dispatch", ExpectedDynamicEdges: 1, ExpectedBoundaryEdges: 0, ExpectedCandidateEdges: 1, ExpectedCandidateTotal: 1},
		{Name: "ts-import-shadow", Dir: "ts-import-shadow", ExpectedDynamicEdges: 1, ExpectedBoundaryEdges: 1},
	}
}
func dynamicCandidateCount(edge *basetypes.Edge) int {
	if edge == nil || edge.Meta == nil {
		return 0
	}
	switch value := edge.Meta[basetypes.MetaCandidateCount].(type) {
	case int:
		return value
	case float64:
		return int(value)
	default:
		return 0
	}
}
func collectDynamicEvaluationResult(t *testing.T, tc dynamicEvaluationCase, absRoot string) dynamicEvaluationResult {
	t.Helper()
	config := newTestdataIndexerConfig()
	if tc.MinResolvedEdges > 0 {
		config = newWebUICompatibleIndexerConfig()
	}
	edges, _, fileCount, nodeCount, edgeCount, failedFiles, skippedFiles, _ := indexerRunWithConfig(t, absRoot, config)
	metrics := dynamicdispatch.Measure(edges)
	edgeResolution := summarizeEdgeResolution(edges)
	result := dynamicEvaluationResult{
		Name:               tc.Name,
		Dir:                tc.Dir,
		FileCount:          fileCount,
		NodeCount:          nodeCount,
		EdgeCount:          edgeCount,
		FailedFiles:        failedFiles,
		SkippedFiles:       skippedFiles,
		Dynamic:            metrics,
		ResolvedEdges:      edgeResolution.Resolved,
		ResolutionTotal:    edgeResolution.Total,
		ResolutionCoverage: edgeResolution.Coverage,
		Resolution:         resolver.SummarizeResolutionMetrics(edges, 0),
	}
	for _, edge := range edges {
		fact := dynamicdispatch.FactFromEdge(edge)
		if !fact.IsDynamic() {
			continue
		}
		candidateCount := dynamicCandidateCount(edge)
		if edgeTargetResolved(edge) {
			result.ResolvedDynamicEdges++
		}
		if candidateCount > 0 {
			result.CandidateBackedEdges++
			result.CandidateTotal += candidateCount
		} else {
			result.BoundaryEdges++
		}
		result.DynamicEdges = append(result.DynamicEdges, dynamicEvaluationEdge{
			FilePath: edge.SourceFile, Line: edge.Line,
			Mechanism: string(fact.Mechanism), Key: fact.Key,
			KeyKind: string(fact.KeyKind), Target: edge.To,
			Resolved: edgeTargetResolved(edge), CandidateCount: candidateCount,
		})
	}
	sort.Slice(result.DynamicEdges, func(i, j int) bool {
		left, right := result.DynamicEdges[i], result.DynamicEdges[j]
		if left.FilePath != right.FilePath {
			return left.FilePath < right.FilePath
		}
		return left.Line < right.Line
	})
	return result
}

// TestIndexer_DynamicDispatchEvaluation measures real testdata evidence and invariants.
func TestIndexer_DynamicDispatchEvaluation(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real dynamic dispatch evaluation in short mode")
	}
	codeindexRoot := indexerGoRepoRootDir(t)
	results := make([]dynamicEvaluationResult, 0, len(dynamicEvaluationCases()))
	for _, tc := range dynamicEvaluationCases() {
		t.Run(tc.Name, func(t *testing.T) {
			absRoot := fixturePath(tc.Dir)
			result := collectDynamicEvaluationResult(t, tc, absRoot)
			require.Zero(t, result.FailedFiles, "real testdata must not have failed files")
			require.Equal(t, tc.ExpectedDynamicEdges, result.Dynamic.DynamicEdgeCount, "dynamic edge count: %+v", result.DynamicEdges)
			require.Equal(t, tc.ExpectedUnknownKeys, result.Dynamic.UnknownKeyCount, "unknown dynamic key count")
			require.Equal(t, tc.ExpectedBoundaryEdges, result.BoundaryEdges, "dynamic boundary count")
			require.Equal(t, tc.ExpectedCandidateEdges, result.CandidateBackedEdges, "candidate-backed dynamic edge count")
			require.Equal(t, tc.ExpectedCandidateTotal, result.CandidateTotal, "candidate total")
			if tc.MinResolvedEdges > 0 {
				t.Logf("edge_quality resolved=%d total=%d coverage=%.0f%%", result.ResolvedEdges, result.ResolutionTotal, result.ResolutionCoverage)
				require.GreaterOrEqual(t, result.ResolvedEdges, tc.MinResolvedEdges, "resolved edge count")
				require.GreaterOrEqual(t, result.ResolutionCoverage, tc.MinResolutionCoverage, "edge resolution coverage")
			}
			results = append(results, result)
			t.Logf("dynamic=%d unknown=%d resolved_dynamic=%d candidate_edges=%d candidate_total=%d boundaries=%d files=%d nodes=%d edges=%d", result.Dynamic.DynamicEdgeCount, result.Dynamic.UnknownKeyCount, result.ResolvedDynamicEdges, result.CandidateBackedEdges, result.CandidateTotal, result.BoundaryEdges, result.FileCount, result.NodeCount, result.EdgeCount)
		})
	}
	outDir := filepath.Join(codeindexRoot, "testdata-indexer-results")
	require.NoError(t, os.MkdirAll(outDir, 0o755))
	raw, err := json.MarshalIndent(results, "", "  ")
	require.NoError(t, err)
	outPath := filepath.Join(outDir, "testdata-dynamic-dispatch-evaluation.json")
	require.NoError(t, os.WriteFile(outPath, raw, 0o644))
	totalDynamic := 0
	for _, result := range results {
		totalDynamic += result.Dynamic.DynamicEdgeCount
	}
	t.Logf("dynamic_evaluation_cases=%d total_dynamic_edges=%d report=%s", len(results), totalDynamic, outPath)
}
