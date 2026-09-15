package testdata_indexer_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

const goRelationshipAnalysisReportName = "testdata-go-relationship-analysis.json"

type goRelationshipAnalysisReport struct {
	Language     string                         `json:"language"`
	SemanticMode string                         `json:"semanticMode"`
	Coverage     goRelationshipCoverage         `json:"coverage"`
	NodeKinds    []analysisCount                `json:"nodeKinds"`
	EdgeKinds    []goEdgeKindStat               `json:"edgeKinds"`
	Queries      []goRelationshipQuery          `json:"queries"`
	Findings     goRelationshipResolverFindings `json:"findings"`
}
type goRelationshipCoverage struct {
	VisibleFiles           int     `json:"visibleFiles"`
	IndexedFiles           int     `json:"indexedFiles"`
	FileCoverageRatio      float64 `json:"fileCoverageRatio"`
	Nodes                  int     `json:"nodes"`
	Edges                  int     `json:"edges"`
	UnresolvedEdges        int     `json:"unresolvedEdges"`
	SyntheticExternalEdges int     `json:"syntheticExternalEdges"`
	LowConfidenceEdges     int     `json:"lowConfidenceEdges"`
}
type goEdgeKindStat struct {
	Kind              string `json:"kind"`
	Total             int    `json:"total"`
	Resolved          int    `json:"resolved"`
	Unresolved        int    `json:"unresolved"`
	SyntheticExternal int    `json:"syntheticExternal"`
	LowConfidence     int    `json:"lowConfidence"`
}
type goRelationshipQuery struct {
	Name    string                 `json:"name"`
	Filter  string                 `json:"filter"`
	Total   int                    `json:"total"`
	Samples []goRelationshipSample `json:"samples"`
}
type goRelationshipResolverFindings struct {
	ExternalTargets []analysisCount        `json:"externalTargets"`
	LowConfidence   []goRelationshipSample `json:"lowConfidence"`
	Unresolved      []goRelationshipSample `json:"unresolved"`
}
type analysisCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}
type goRelationshipSample struct {
	Kind            string                    `json:"kind"`
	ModuleClass     basetypes.ModuleClass     `json:"targetModuleClass,omitempty"`
	ResolutionState basetypes.ResolutionState `json:"resolutionState,omitempty"`
	SourceFile      string                    `json:"sourceFile"`
	Line            int                       `json:"line"`
	From            string                    `json:"from"`
	To              string                    `json:"to"`
	ToName          string                    `json:"toName,omitempty"`
	ToKind          string                    `json:"toKind,omitempty"`
	ToPkgName       string                    `json:"toPkgName,omitempty"`
	ToEcosys        string                    `json:"toEcosys,omitempty"`
	Resolved        bool                      `json:"resolved"`
	Origin          string                    `json:"origin,omitempty"`
	Confidence      float64                   `json:"confidence,omitempty"`
}

// TestIndexer_GoRelationshipAnalysis_WebUIConfig generates a Go relationship analysis snapshot
// with the same semantic provider configuration used by mgsast WebUI.
func TestIndexer_GoRelationshipAnalysis_WebUIConfig(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join(".."))
	require.NoError(t, err)
	tc := langTestCase{Name: "go", Dir: "go", Supported: true}
	absRoot := easyFixturePath(tc.Dir)
	edges, nodes, fileCount, nodeCount, edgeCount, failedFiles, skippedFiles, _ := indexerRunWithConfig(t, absRoot, newWebUICompatibleIndexerConfig())
	require.Zero(t, failedFiles, "Go testdata indexing should not fail files")
	require.Zero(t, skippedFiles, "Go testdata indexing should not skip files")
	assertLanguageSupportStatus(t, tc, absRoot, fileCount, nodeCount, edgeCount)
	visibleFiles, err := scanVisibleFiles(absRoot)
	require.NoError(t, err)
	report := buildGoRelationshipReport(visibleFiles, nodes, edges, fileCount)
	require.Greater(t, report.Coverage.Nodes, 0)
	require.Greater(t, report.Coverage.Edges, 0)
	require.NotEmpty(t, report.Queries)
	// The semantic baseline excludes file->local defines edges and cross-slot
	// propagation of a callable's primary return type.
	requireEdgeResolutionCoverage(t, "vulndemo/easy/go", edges, 120, 100)
	outDir := filepath.Join(repoRoot, "testdata-indexer-results")
	require.NoError(t, os.MkdirAll(outDir, 0o755))
	raw, err := json.MarshalIndent(report, "", "  ")
	require.NoError(t, err)
	outPath := filepath.Join(outDir, goRelationshipAnalysisReportName)
	require.NoError(t, os.WriteFile(outPath, raw, 0o644))
	t.Logf("Go relationship analysis report written: %s", outPath)
}

// TestIndexer_GoRelationshipAnalysis_NoGoAnalysis verifies exact standard-library
// endpoint materialization without compiler-level Go analysis.
func TestIndexer_GoRelationshipAnalysis_NoGoAnalysis(t *testing.T) {
	absRoot := easyFixturePath("go")
	edges, _, _, _, _, failedFiles, skippedFiles, _ := indexerRun(t, absRoot)
	require.Zero(t, failedFiles, "Go testdata indexing should not fail files")
	require.Zero(t, skippedFiles, "Go testdata indexing should not skip files")
	stats := summarizeEdgeResolution(edges)
	require.GreaterOrEqual(t, stats.Resolved, 92, "resolved edge count without Go Analysis")
	require.Equal(t, 100.0, stats.Coverage, "edge resolution coverage without Go Analysis")
}

func buildGoRelationshipReport(
	visibleFiles []string,
	nodes []*basetypes.Node,
	edges []*basetypes.Edge,
	indexedFiles int,
) goRelationshipAnalysisReport {
	return goRelationshipAnalysisReport{
		Language:     "go",
		SemanticMode: "go_analysis",
		Coverage:     buildGoRelationshipCoverage(visibleFiles, nodes, edges, indexedFiles),
		NodeKinds:    countGoNodeKinds(nodes),
		EdgeKinds:    buildGoEdgeKindStats(edges),
		Queries:      buildGoRelationshipQueries(edges),
		Findings: goRelationshipResolverFindings{
			ExternalTargets: countGoExternalTargets(edges),
			LowConfidence:   sampleGoEdges(filterGoEdges(edges, isGoLowConfidenceEdge), 8),
			Unresolved:      sampleGoEdges(filterGoEdges(edges, isGoUnresolvedEdge), 8),
		},
	}
}
func buildGoRelationshipCoverage(
	visibleFiles []string,
	nodes []*basetypes.Node,
	edges []*basetypes.Edge,
	indexedFiles int,
) goRelationshipCoverage {
	return goRelationshipCoverage{
		VisibleFiles:           len(visibleFiles),
		IndexedFiles:           indexedFiles,
		FileCoverageRatio:      ratioForGoReport(indexedFiles, len(visibleFiles)),
		Nodes:                  len(nodes),
		Edges:                  len(edges),
		UnresolvedEdges:        countGoEdges(edges, isGoUnresolvedEdge),
		SyntheticExternalEdges: countGoEdges(edges, isGoSyntheticExternalEdge),
		LowConfidenceEdges:     countGoEdges(edges, isGoLowConfidenceEdge),
	}
}
func buildGoRelationshipQueries(edges []*basetypes.Edge) []goRelationshipQuery {
	return []goRelationshipQuery{
		newGoRelationshipQuery("calls", "kind=calls", edges, hasGoKind(basetypes.EdgeCalls)),
		newGoRelationshipQuery("type_relations", "kind in [implements,typed_as,returns]", edges, isGoTypeRelationEdge),
		newGoRelationshipQuery("dataflow", "kind in [reads,writes,arg_of,value_flow]", edges, isGoDataflowEdge),
		newGoRelationshipQuery("external", "source in [std,dep,rpc,miss]", edges, isGoSyntheticExternalEdge),
		newGoRelationshipQuery("unresolved", "to starts with UNRS", edges, isGoUnresolvedEdge),
	}
}
func newGoRelationshipQuery(
	name string,
	filter string,
	edges []*basetypes.Edge,
	match func(*basetypes.Edge) bool,
) goRelationshipQuery {
	matches := filterGoEdges(edges, match)
	return goRelationshipQuery{
		Name:    name,
		Filter:  filter,
		Total:   len(matches),
		Samples: sampleGoEdges(matches, 8),
	}
}
func buildGoEdgeKindStats(edges []*basetypes.Edge) []goEdgeKindStat {
	byKind := make(map[string][]*basetypes.Edge)
	for _, e := range edges {
		if e != nil {
			byKind[string(e.Kind)] = append(byKind[string(e.Kind)], e)
		}
	}
	kinds := sortedGoKeys(byKind)
	stats := make([]goEdgeKindStat, 0, len(kinds))
	for _, kind := range kinds {
		es := byKind[kind]
		stats = append(stats, goEdgeKindStat{
			Kind:              kind,
			Total:             len(es),
			Resolved:          countGoEdges(es, edgeTargetResolved),
			Unresolved:        countGoEdges(es, isGoUnresolvedEdge),
			SyntheticExternal: countGoEdges(es, isGoSyntheticExternalEdge),
			LowConfidence:     countGoEdges(es, isGoLowConfidenceEdge),
		})
	}
	return stats
}
func countGoNodeKinds(nodes []*basetypes.Node) []analysisCount {
	counts := make(map[string]int)
	for _, n := range nodes {
		if n != nil {
			counts[string(n.Kind)]++
		}
	}
	return sortedGoCounts(counts)
}
func countGoExternalTargets(edges []*basetypes.Edge) []analysisCount {
	counts := make(map[string]int)
	for _, e := range edges {
		if isGoSyntheticExternalEdge(e) {
			tn := basetypes.ToNodeFromID(e.To)
			counts[string(tn.NodeKind)+"|"+tn.Name+"|"+tn.PkgName]++
		}
	}
	return topGoCounts(counts, 12)
}
func filterGoEdges(edges []*basetypes.Edge, match func(*basetypes.Edge) bool) []*basetypes.Edge {
	out := make([]*basetypes.Edge, 0, len(edges))
	for _, e := range edges {
		if e != nil && match(e) {
			out = append(out, e)
		}
	}
	return out
}
func countGoEdges(edges []*basetypes.Edge, match func(*basetypes.Edge) bool) int {
	count := 0
	for _, e := range edges {
		if e != nil && match(e) {
			count++
		}
	}
	return count
}
func sampleGoEdges(edges []*basetypes.Edge, limit int) []goRelationshipSample {
	sorted := append([]*basetypes.Edge(nil), edges...)
	sort.Slice(sorted, func(i, j int) bool {
		return goEdgeSortKey(sorted[i]) < goEdgeSortKey(sorted[j])
	})
	if len(sorted) > limit {
		sorted = sorted[:limit]
	}
	out := make([]goRelationshipSample, 0, len(sorted))
	for _, e := range sorted {
		out = append(out, newGoRelationshipSample(e))
	}
	return out
}
func newGoRelationshipSample(e *basetypes.Edge) goRelationshipSample {
	tn := basetypes.ToNodeFromID(e.To)
	return goRelationshipSample{
		Kind:            string(e.Kind),
		ModuleClass:     e.TargetModuleClass,
		ResolutionState: e.ResolutionState,
		SourceFile:      e.SourceFile,
		Line:            e.Line,
		From:            e.From,
		To:              e.To,
		ToName:          tn.Name,
		ToKind:          string(tn.NodeKind),
		ToPkgName:       tn.PkgName,
		ToEcosys:        tn.Ecosys,
		Resolved:        edgeTargetResolved(e),
		Origin:          e.Origin,
		Confidence:      basetypes.OriginScore(e.Origin),
	}
}
func hasGoKind(kind basetypes.EdgeKind) func(*basetypes.Edge) bool {
	return func(e *basetypes.Edge) bool {
		return e != nil && e.Kind == kind
	}
}
func isGoTypeRelationEdge(e *basetypes.Edge) bool {
	if e == nil {
		return false
	}
	return e.Kind == basetypes.EdgeImplements ||
		e.Kind == basetypes.EdgeTypedAs ||
		e.Kind == basetypes.EdgeReturns
}
func isGoDataflowEdge(e *basetypes.Edge) bool {
	if e == nil {
		return false
	}
	return e.Kind == basetypes.EdgeReads ||
		e.Kind == basetypes.EdgeWrites ||
		e.Kind == basetypes.EdgeArgOf ||
		e.Kind == basetypes.EdgeValueFlow
}
func isGoUnresolvedEdge(e *basetypes.Edge) bool {
	return e == nil || !edgeTargetResolved(e)
}
func isGoSyntheticExternalEdge(e *basetypes.Edge) bool {
	if e == nil {
		return false
	}
	return basetypes.IsExternalEdge(e)
}
func isGoLowConfidenceEdge(e *basetypes.Edge) bool {
	return e != nil && basetypes.OriginScore(e.Origin) > 0 && basetypes.OriginScore(e.Origin) < 0.8
}
func sortedGoKeys(values map[string][]*basetypes.Edge) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
func sortedGoCounts(counts map[string]int) []analysisCount {
	out := make([]analysisCount, 0, len(counts))
	for key, count := range counts {
		out = append(out, analysisCount{Name: key, Count: count})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
func topGoCounts(counts map[string]int, limit int) []analysisCount {
	out := sortedGoCounts(counts)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Count == out[j].Count {
			return out[i].Name < out[j].Name
		}
		return out[i].Count > out[j].Count
	})
	if len(out) > limit {
		return out[:limit]
	}
	return out
}
func goEdgeSortKey(e *basetypes.Edge) string {
	if e == nil {
		return ""
	}
	return e.SourceFile + "|" + string(e.Kind) + "|" + e.To
}
func ratioForGoReport(numerator int, denominator int) float64 {
	if denominator == 0 {
		return 0
	}
	return float64(numerator) / float64(denominator)
}
