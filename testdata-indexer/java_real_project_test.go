package testdata_indexer_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/java"
)

const commonsCLIJavaPath = "src/main/java/org/apache/commons/cli/"

type javaProjectTruth struct {
	Version int                 `json:"version"`
	Commit  string              `json:"commit"`
	Calls   [][]json.RawMessage `json:"calls"`
}

type javaProjectCall struct {
	File       string
	Line       int
	Expression string
	Owner      string
	TargetFile string
	TargetLine int
	TargetType string
	TargetName string
}

type javaProjectObservation struct {
	Status          string
	CandidateHit    bool
	ExtraCandidates int
}

// TestIndexer_JavaRealProjectTruth audits source-reviewed calls without inferring truth from the graph.
func TestIndexer_JavaRealProjectTruth(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping pinned real-project indexing and truth evaluation in short mode")
	}
	root := otherFixturePath("lexical-real-projects", "commons-cli")
	truths := loadJavaProjectTruth(t)
	rawCalls := rawJavaProjectCalls(t, root, truths)
	cfg := newTestdataIndexerConfig()
	cfg.ExcludeTests = true
	edges, nodes, files, _, _, failed, skipped, timings := indexerRunWithConfig(t, root, cfg)
	require.Zero(t, failed)
	byID := make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		byID[node.ID] = node
	}
	counts := map[string]int{}
	candidateHits, extraCandidates := 0, 0
	for _, truth := range truths {
		t.Run(fmt.Sprintf("%s:%d:%s", truth.File, truth.Line, truth.Expression), func(t *testing.T) {
			observation := evaluateJavaProjectCall(t, root, truth, edges, byID)
			counts[observation.Status]++
			if observation.CandidateHit {
				candidateHits++
			}
			extraCandidates += observation.ExtraCandidates
			require.True(t, rawCalls[javaProjectCallKey(t, root, truth)], "source call missing before resolver")
		})
	}
	metrics := resolver.SummarizeResolutionMetrics(edges, 0)
	report, err := json.Marshal(map[string]any{"truth_sites": len(truths), "counts": counts, "candidate_hits": candidateHits, "extra_candidates": extraCandidates, "resolution": metrics, "files": files, "skipped": skipped, "index_seconds": timings.IndexCtx.Seconds()})
	require.NoError(t, err)
	t.Logf("JAVA_REAL_PROJECT_REPORT=%s", report)
	require.Zero(t, counts["wrong_binding"], "confirmed targets must match independent source truth")
	require.Zero(t, counts["missing"], "source calls must not disappear")
	require.GreaterOrEqual(t, counts["confirmed"], 31, "confirmed recall must not regress")
	require.Equal(t, counts["candidate"], candidateHits, "every retained candidate set must include the reviewed target")
	require.Zero(t, extraCandidates, "reviewed candidate sets must not grow unrelated targets")
}

// loadJavaProjectTruth decodes the reviewed, versioned source-position manifest.
func loadJavaProjectTruth(t *testing.T) []javaProjectCall {
	t.Helper()
	raw, err := os.ReadFile(otherFixturePath("lexical-real-projects", "java_truth.json"))
	require.NoError(t, err)
	var manifest javaProjectTruth
	require.NoError(t, json.Unmarshal(raw, &manifest))
	require.Equal(t, 1, manifest.Version)
	require.Equal(t, "698b238276c0e22e97e4aec703a0b00201d29666", manifest.Commit)
	var calls []javaProjectCall
	for _, row := range manifest.Calls {
		require.Len(t, row, 8)
		var call javaProjectCall
		fields := []any{&call.File, &call.Line, &call.Expression, &call.Owner, &call.TargetFile, &call.TargetLine, &call.TargetType, &call.TargetName}
		for i, field := range fields {
			require.NoError(t, json.Unmarshal(row[i], field))
		}
		calls = append(calls, call)
	}
	require.GreaterOrEqual(t, len(calls), 30)
	return calls
}

// evaluateJavaProjectCall checks the complete selected source declaration at one exact occurrence.
func evaluateJavaProjectCall(t *testing.T, root string, truth javaProjectCall, edges []*basetypes.Edge, byID map[string]*basetypes.Node) javaProjectObservation {
	t.Helper()
	key := javaProjectCallKey(t, root, truth)
	observation := javaProjectObservation{Status: "missing"}
	var expectedID string
	for id, declaration := range byID {
		if declaration.Kind == basetypes.KindMethod && declaration.FilePath == commonsCLIJavaPath+truth.TargetFile && declaration.StartLine == truth.TargetLine && declaration.TypeName == truth.TargetType && declaration.Name == truth.TargetName {
			require.Empty(t, expectedID, "truth target must select one declaration")
			expectedID = id
		}
	}
	require.NotEmpty(t, expectedID, "truth declaration missing from graph")
	var actual []string
	for _, edge := range edges {
		if edge.Kind != basetypes.EdgeCalls || fmt.Sprintf("%s:%d:%d", edge.SourceFile, edge.Line, edge.SourceCol) != key {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if target.Name != truth.TargetName && target.Method != truth.TargetName {
			continue
		}
		owner := byID[edge.From]
		require.NotNil(t, owner)
		require.Equal(t, truth.Owner, owner.Name, "caller at %s", key)
		actual = append(actual, fmt.Sprintf("%s:%d:%s.%s state=%d lexical=%v", target.FilePath, target.StartLine, target.TypeName, target.Name, edge.ResolutionState, edge.Meta[basetypes.MetaLexicalState]))
		if !target.IsResolved {
			observation.Status = "unknown"
			if basetypes.HasCandidateEvidence(edge) {
				observation = javaProjectCandidateObservation(t, edge, expectedID)
			}
			continue
		}
		if edge.To == expectedID {
			observation.Status = "confirmed"
			continue
		}
		observation.Status = "wrong_binding"
	}
	require.LessOrEqual(t, len(actual), 1, "call occurrence must not have competing primary edges")
	t.Logf("JAVA_TRUTH %s %s -> %s:%d %s.%s status=%s candidate_hit=%t extras=%d actual=%v", key, truth.Expression, truth.TargetFile, truth.TargetLine, truth.TargetType, truth.TargetName, observation.Status, observation.CandidateHit, observation.ExtraCandidates, actual)
	return observation
}

// javaProjectCandidateObservation compares each candidate identity against independent source truth.
func javaProjectCandidateObservation(t *testing.T, edge *basetypes.Edge, expectedID string) javaProjectObservation {
	t.Helper()
	observation := javaProjectObservation{Status: "candidate"}
	candidates, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
	require.NoError(t, err)
	for _, candidate := range candidates {
		if candidate.CandidateID == expectedID {
			observation.CandidateHit = true
		} else {
			observation.ExtraCandidates++
		}
	}
	return observation
}

// javaProjectCallKey validates the source anchor and derives its public one-based position.
func javaProjectCallKey(t *testing.T, root string, truth javaProjectCall) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(commonsCLIJavaPath+truth.File)))
	require.NoError(t, err)
	lines := strings.Split(string(raw), "\n")
	require.GreaterOrEqual(t, len(lines), truth.Line)
	index := strings.Index(lines[truth.Line-1], truth.Expression)
	require.NotEqual(t, -1, index, "truth source changed: %s:%d", truth.File, truth.Line)
	return fmt.Sprintf("%s:%d:%d", commonsCLIJavaPath+truth.File, truth.Line, basetypes.SourceColumnFromTreeSitterColumn(uint32(index)))
}

// rawJavaProjectCalls checks parser emission separately from resolver decisions.
func rawJavaProjectCalls(t *testing.T, root string, truths []javaProjectCall) map[string]bool {
	t.Helper()
	seen := map[string]bool{}
	positions := map[string]bool{}
	for _, truth := range truths {
		if seen[truth.File] {
			continue
		}
		seen[truth.File] = true
		path := commonsCLIJavaPath + truth.File
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		require.NoError(t, err)
		result, err := java.NewJavaExtractor().Extract(path, raw, nil)
		require.NoError(t, err)
		for _, edge := range result.Edges {
			if edge.Kind == basetypes.EdgeCalls {
				positions[fmt.Sprintf("%s:%d:%d", edge.SourceFile, edge.Line, edge.SourceCol)] = true
			}
		}
	}
	return positions
}
