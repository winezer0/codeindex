package testdata_indexer_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/parser/basetypes"
)

// TestRealProjectRandomReview evaluates the frozen source-reviewed textual sample separately.
func TestRealProjectRandomReview(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping frozen random-stratum real-project indexing in short mode")
	}
	raw, err := os.ReadFile(otherFixturePath("lexical-real-projects", "random_review.json"))
	require.NoError(t, err)
	var manifest struct {
		Version int                 `json:"version"`
		Seed    string              `json:"seed"`
		Reviews [][]json.RawMessage `json:"reviews"`
	}
	require.NoError(t, json.Unmarshal(raw, &manifest))
	require.Equal(t, 1, manifest.Version)
	require.Equal(t, "20261024", manifest.Seed)
	require.Len(t, manifest.Reviews, 25)
	for _, spec := range realProjectCases() {
		if spec.language == "php" {
			continue
		}
		t.Run(spec.language, func(t *testing.T) {
			root := otherFixturePath("lexical-real-projects", spec.directory)
			var reviewedPositions []string
			for _, row := range manifest.Reviews {
				var language, file string
				var line, column int
				for i, value := range []any{&language, &file, &line, &column} {
					require.NoError(t, json.Unmarshal(row[i], value))
				}
				if language == spec.language {
					reviewedPositions = append(reviewedPositions, fmt.Sprintf("%s:%d:%d", file, line, column))
				}
			}
			require.Equal(t, reviewedPositions, sampledSourcePositions(t, spec))
			cfg := newTestdataIndexerConfig()
			cfg.ExcludeTests = !spec.includeTests
			edges, nodes, _, _, _, failed, _, _ := indexerRunWithConfig(t, root, cfg)
			require.Zero(t, failed)
			byID := map[string]*basetypes.Node{}
			for _, node := range nodes {
				byID[node.ID] = node
			}
			if spec.language == "java" || spec.language == "rust" || spec.language == "cpp" {
				truths := loadSourceProjectTruth(t, "random_"+spec.language+"_truth.json", spec.commit, "")
				for _, truth := range truths {
					got := evaluateSourceProjectCall(t, root, truth, edges, byID)
					require.NotEqual(t, "wrong_binding", got.Status)
					require.NotEqual(t, "missing", got.Status)
				}
			}
			for _, row := range manifest.Reviews {
				require.Len(t, row, 7)
				var language, file, expression, category, evidence string
				var line, column int
				for i, value := range []any{&language, &file, &line, &column, &expression, &category, &evidence} {
					require.NoError(t, json.Unmarshal(row[i], value))
				}
				if language != spec.language {
					continue
				}
				source, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
				require.NoError(t, err)
				text := strings.Split(string(source), "\n")[line-1]
				require.True(t, strings.HasPrefix(text[column-1:], expression))
				if category == "non_call" {
					continue
				}
				var calls []*basetypes.Edge
				for _, edge := range edges {
					if edge.Kind == basetypes.EdgeCalls && edge.SourceFile == file && edge.Line == line && edge.SourceCol == column {
						calls = append(calls, edge)
					}
				}
				require.NotEmpty(t, calls, "independent random source call missing: %s:%d:%d", file, line, column)
				for _, edge := range calls {
					if category == "external" && !basetypes.IsUnresolvedTarget(edge.To) {
						target := byID[edge.To]
						require.NotNil(t, target)
						require.Empty(t, target.FilePath, "external library call must not bind to an unrelated project declaration")
					}
					t.Logf("RANDOM_SOURCE_REVIEW %s:%d:%d category=%s state=%d target=%s evidence=%s", file, line, column, category, edge.ResolutionState, fmt.Sprint(basetypes.ToNodeFromID(edge.To)), evidence)
				}
			}
		})
	}
}

// sampledSourcePositions reproduces the textual draw without consulting parser or graph output.
func sampledSourcePositions(t *testing.T, spec realProjectCase) []string {
	truths := loadSourceProjectTruth(t, spec.language+"_truth.json", spec.commit, spec.prefix)
	files, directed := map[string]bool{}, map[string]bool{}
	for _, truth := range truths {
		files[truth.File] = true
		directed[fmt.Sprintf("%s:%d", truth.File, truth.Line)] = true
	}
	pattern := regexp.MustCompile(`\$?[A-Za-z_]\w*(?:(?:\.|->|::)[A-Za-z_]\w*)+\s*\(`)
	if spec.language == "c" {
		pattern = regexp.MustCompile(`\b[A-Za-z_]\w*\s*\(`)
	}
	type draw struct{ key, rank string }
	var draws []draw
	for file := range files {
		raw, err := os.ReadFile(otherFixturePath("lexical-real-projects", spec.directory, file))
		require.NoError(t, err)
		for row, text := range strings.Split(string(raw), "\n") {
			if directed[fmt.Sprintf("%s:%d", file, row+1)] {
				continue
			}
			for _, match := range pattern.FindAllStringIndex(text, -1) {
				key := fmt.Sprintf("%s:%d:%d", file, row+1, match[0]+1)
				rank := fmt.Sprintf("%x", sha256.Sum256([]byte("20261024:"+spec.language+":"+key)))
				draws = append(draws, draw{key, rank})
			}
		}
	}
	sort.Slice(draws, func(i, j int) bool { return draws[i].rank < draws[j].rank })
	require.GreaterOrEqual(t, len(draws), 5)
	var positions []string
	for _, entry := range draws[:5] {
		positions = append(positions, entry.key)
	}
	return positions
}
