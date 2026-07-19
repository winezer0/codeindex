package testdata_indexer_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer3"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

type parserResolverDiffCase struct {
	name     string
	dir      string
	language string
}

// TestIndexer_MultiLanguage_DeltaEdges ????? parser/resolver ?????
func TestIndexer_MultiLanguage_DeltaEdges(t *testing.T) {
	repoRoot := indexerGoRepoRootDir(t)
	outDir := filepath.Join(repoRoot, "testdata-indexer", "reports")

	cases := []parserResolverDiffCase{
		{name: "java", dir: "java", language: basetypes.LanguageJava},
		{name: "kotlin", dir: "kotlin", language: basetypes.LanguageKotlin},
		{name: "php", dir: "php", language: basetypes.LanguagePHP},
		{name: "typescript", dir: "ts", language: basetypes.LanguageTypeScript},
		{name: "python", dir: "python", language: basetypes.LanguagePython},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parserGraph := graph_memory.New()
			parseTestdataLanguage(t, parserGraph, filepath.Join(repoRoot, "testdata", tc.dir), tc.language)
			parserEdges := indexerGoCloneEdges(parserGraph.AllEdges())

			resolvedEdges := indexLanguageWithResolver(t, filepath.Join(repoRoot, "testdata", tc.dir))
			diff := indexerGoDiffEdges(parserEdges, resolvedEdges)
			summary := indexerGoSummarizeEdges(diff)

			writeLanguageDiffArtifacts(t, outDir, tc.name, parserEdges, resolvedEdges, diff, summary)
			require.NotEmpty(t, parserEdges)
			require.NotEmpty(t, resolvedEdges)
		})
	}
}

func parseTestdataLanguage(t *testing.T, g graph_store.Store, root string, language string) {
	t.Helper()
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()
	ext, ok := reg.GetByLanguage(language)
	require.True(t, ok)

	paths := collectExtractorFiles(t, root, ext.Extensions())
	for _, rel := range paths {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		src, err := os.ReadFile(abs)
		require.NoError(t, err)
		res, err := ext.Extract(rel, src, nil)
		require.NoError(t, err)
		g.AddBatch(res.Nodes, res.Edges)
	}
}

func collectExtractorFiles(t *testing.T, root string, exts []string) []string {
	t.Helper()
	extSet := map[string]bool{}
	for _, ext := range exts {
		extSet[ext] = true
	}
	var relPaths []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !extSet[filepath.Ext(path)] {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		relPaths = append(relPaths, filepath.ToSlash(rel))
		return nil
	})
	require.NoError(t, err)
	sort.Strings(relPaths)
	return relPaths
}

func indexLanguageWithResolver(t *testing.T, root string) []*basetypes.Edge {
	t.Helper()
	g := graph_memory.New()
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()
	cfg := indexer3.DefaultConfig()
	cfg.CrashIsolation = false
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.EnableContracts = false
	cfg.MaxWorkers = 1

	idx, err := indexer3.New(g, reg, cfg, zap.NewNop())
	require.NoError(t, err)
	defer func() { _ = idx.Close() }()

	res, err := idx.IndexCtx(t.Context(), root)
	require.NoError(t, err)
	require.NotNil(t, res)
	return indexerGoCloneEdges(idx.Graph().AllEdges())
}

func writeLanguageDiffArtifacts(
	t *testing.T, outDir string, lang string,
	parserEdges, resolvedEdges []*basetypes.Edge,
	diff indexerGoEdgeDiff, summary []indexerGoEdgeKindSummary,
) {
	t.Helper()
	require.NoError(t, os.MkdirAll(outDir, 0o755))
	writeJSONArtifact(t, filepath.Join(outDir, "testdata-"+lang+"-indexer-parser.edges.json"), parserEdges)
	writeJSONArtifact(t, filepath.Join(outDir, "testdata-"+lang+"-indexer-resolved.edges.json"), resolvedEdges)
	writeJSONArtifact(t, filepath.Join(outDir, "testdata-"+lang+"-indexer-resolved.diff.json"), diff)
	writeJSONArtifact(t, filepath.Join(outDir, "testdata-"+lang+"-indexer-resolved.diff_summary.json"), summary)
}

func writeJSONArtifact(t *testing.T, path string, value any) {
	t.Helper()
	raw, err := json.MarshalIndent(value, "", "  ")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, raw, 0o644))
}
