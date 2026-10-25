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

type sourceProjectTruth struct {
	Version int                 `json:"version"`
	Commit  string              `json:"commit"`
	Calls   [][]json.RawMessage `json:"calls"`
}

type sourceProjectCall struct {
	File       string
	Line       int
	Expression string
	Owner      string
	TargetFile string
	TargetLine int
	TargetType string
	TargetName string
}

type sourceProjectObservation struct {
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
	rawCalls := rawSourceProjectCalls(t, root, truths, java.NewJavaExtractor())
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
			observation := evaluateSourceProjectCall(t, root, truth, edges, byID)
			counts[observation.Status]++
			if observation.CandidateHit {
				candidateHits++
			}
			extraCandidates += observation.ExtraCandidates
			require.True(t, rawCalls[sourceProjectCallKey(t, root, truth)+":"+truth.TargetName], "source call missing before resolver")
		})
	}
	metrics := resolver.SummarizeResolutionMetrics(edges, 0)
	report, err := json.Marshal(map[string]any{"truth_sites": len(truths), "counts": counts, "candidate_hits": candidateHits, "extra_candidates": extraCandidates, "resolution": metrics, "files": files, "skipped": skipped, "index_seconds": timings.IndexCtx.Seconds()})
	require.NoError(t, err)
	t.Logf("JAVA_REAL_PROJECT_REPORT=%s", report)
	require.Zero(t, counts["wrong_binding"], "confirmed targets must match independent source truth")
	require.Zero(t, counts["missing"], "source calls must not disappear")
	require.Zero(t, counts["declaration_missing"], "reviewed declarations must remain available")
	require.GreaterOrEqual(t, counts["confirmed"], 31, "confirmed recall must not regress")
	require.Equal(t, counts["candidate"], candidateHits, "every retained candidate set must include the reviewed target")
	require.Zero(t, extraCandidates, "reviewed candidate sets must not grow unrelated targets")
}

// loadJavaProjectTruth decodes the reviewed, versioned source-position manifest.
func loadJavaProjectTruth(t *testing.T) []sourceProjectCall {
	calls := loadSourceProjectTruth(t, "java_truth.json", "698b238276c0e22e97e4aec703a0b00201d29666", commonsCLIJavaPath)
	require.Len(t, calls, 36)
	return calls
}

// loadSourceProjectTruth decodes reviewed positions independently of indexer output.
func loadSourceProjectTruth(t *testing.T, name, commit, prefix string) []sourceProjectCall {
	t.Helper()
	raw, err := os.ReadFile(otherFixturePath("lexical-real-projects", name))
	require.NoError(t, err)
	var manifest sourceProjectTruth
	require.NoError(t, json.Unmarshal(raw, &manifest))
	require.Equal(t, 1, manifest.Version)
	require.Equal(t, commit, manifest.Commit)
	var calls []sourceProjectCall
	for _, row := range manifest.Calls {
		require.Len(t, row, 8)
		var call sourceProjectCall
		fields := []any{&call.File, &call.Line, &call.Expression, &call.Owner, &call.TargetFile, &call.TargetLine, &call.TargetType, &call.TargetName}
		for i, field := range fields {
			require.NoError(t, json.Unmarshal(row[i], field))
		}
		call.File = prefix + call.File
		call.TargetFile = prefix + call.TargetFile
		calls = append(calls, call)
	}
	require.NotEmpty(t, calls, "small projects must disclose sample size instead of duplicating calls")
	return calls
}

// evaluateSourceProjectCall checks the complete selected source declaration at one exact occurrence.
func evaluateSourceProjectCall(t *testing.T, root string, truth sourceProjectCall, edges []*basetypes.Edge, byID map[string]*basetypes.Node) sourceProjectObservation {
	t.Helper()
	key := sourceProjectCallKey(t, root, truth)
	observation := sourceProjectObservation{Status: "missing"}
	var expectedID string
	for id, declaration := range byID {
		if (declaration.Kind == basetypes.KindMethod || declaration.Kind == basetypes.KindFunction) && declaration.FilePath == truth.TargetFile && sourceProjectDeclarationLine(declaration) == truth.TargetLine && declaration.TypeName == truth.TargetType && declaration.Name == truth.TargetName {
			require.Empty(t, expectedID, "truth target must select one declaration")
			expectedID = id
		}
	}
	if expectedID == "" {
		for _, declaration := range byID {
			if declaration.Name == truth.TargetName {
				t.Logf("SOURCE_DECLARATION_GAP kind=%s file=%s line=%d type=%q name=%s", declaration.Kind, declaration.FilePath, sourceProjectDeclarationLine(declaration), declaration.TypeName, declaration.Name)
			}
		}
	}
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
			if expectedID == "" {
				if basetypes.HasCandidateEvidence(edge) {
					observation = sourceProjectCandidateObservation(t, edge, expectedID)
				}
				observation.Status = "declaration_missing"
				continue
			}
			if basetypes.HasCandidateEvidence(edge) {
				observation = sourceProjectCandidateObservation(t, edge, expectedID)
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
	t.Logf("SOURCE_TRUTH %s %s -> %s:%d %s.%s status=%s candidate_hit=%t extras=%d actual=%v", key, truth.Expression, truth.TargetFile, truth.TargetLine, truth.TargetType, truth.TargetName, observation.Status, observation.CandidateHit, observation.ExtraCandidates, actual)
	return observation
}

// sourceProjectCandidateObservation compares each candidate identity against independent source truth.
func sourceProjectCandidateObservation(t *testing.T, edge *basetypes.Edge, expectedID string) sourceProjectObservation {
	t.Helper()
	observation := sourceProjectObservation{Status: "candidate"}
	candidates, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
	require.NoError(t, err)
	for _, candidate := range candidates {
		if candidate.CandidateID == expectedID {
			observation.CandidateHit = true
		} else {
			observation.ExtraCandidates++
		}
	}
	if !observation.CandidateHit {
		var identities []string
		for _, candidate := range candidates {
			identities = append(identities, candidate.CandidateID)
		}
		t.Logf("SOURCE_CANDIDATE_GAP expected=%s call_arity=%v candidates=%v", expectedID, edge.ArgCount, identities)
	}
	return observation
}

// sourceProjectCallKey validates the source anchor and derives its public one-based position.
func sourceProjectCallKey(t *testing.T, root string, truth sourceProjectCall) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(truth.File)))
	require.NoError(t, err)
	lines := strings.Split(string(raw), "\n")
	require.GreaterOrEqual(t, len(lines), truth.Line)
	index := strings.Index(lines[truth.Line-1], truth.Expression)
	require.NotEqual(t, -1, index, "truth source changed: %s:%d", truth.File, truth.Line)
	return fmt.Sprintf("%s:%d:%d", truth.File, truth.Line, basetypes.SourceColumnFromTreeSitterColumn(uint32(index)))
}

// sourceProjectDeclarationLine uses exact name-token facts when attributes precede a declaration.
func sourceProjectDeclarationLine(node *basetypes.Node) int {
	if identity, ok := node.Meta[basetypes.MetaLexicalDeclaration].(string); ok {
		var line, column int
		if count, err := fmt.Sscanf(identity, "%d:%d", &line, &column); err == nil && count == 2 {
			return line
		}
	}
	return node.StartLine
}

// rawSourceProjectCalls checks parser emission separately from resolver decisions.
func rawSourceProjectCalls(t *testing.T, root string, truths []sourceProjectCall, extractor basetypes.Extractor) map[string]bool {
	t.Helper()
	seen := map[string]bool{}
	positions := map[string]bool{}
	for _, truth := range truths {
		if seen[truth.File] {
			continue
		}
		seen[truth.File] = true
		path := truth.File
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		require.NoError(t, err)
		result, err := extractor.Extract(path, raw, nil)
		require.NoError(t, err)
		if result.Tree != nil {
			t.Cleanup(result.Tree.Close)
		}
		for _, edge := range result.Edges {
			if edge.Kind == basetypes.EdgeCalls {
				target := basetypes.ToNodeFromID(edge.To)
				name := target.Name
				if target.Method != "" {
					name = target.Method
				}
				positions[fmt.Sprintf("%s:%d:%d:%s", edge.SourceFile, edge.Line, edge.SourceCol, name)] = true
			}
		}
	}
	return positions
}
