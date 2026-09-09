package testdata_indexer_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	indexerlanguage "github.com/winezer0/codeindex/indexer/language"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/langutils/callable"
	"github.com/winezer0/parser/tsmgr"
)

type parserResolverDiffCase struct {
	name     string
	dir      string
	language string
}

// TestIndexer_MultiLanguage_DeltaEdges compares edge differences between parser and resolver stages across multiple languages.
func TestIndexer_MultiLanguage_DeltaEdges(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping multi-language indexer fixture in short mode")
	}
	repoRoot := indexerGoRepoRootDir(t)
	outDir := filepath.Join(repoRoot, "testdata-indexer-results")
	cases := []parserResolverDiffCase{
		{name: "c", dir: "c", language: basetypes.LanguageC},
		{name: "cpp", dir: "cpp", language: basetypes.LanguageCpp},
		{name: "cs", dir: "cs", language: basetypes.LanguageCSharp},
		{name: "java", dir: "java", language: basetypes.LanguageJava},
		{name: "js", dir: "js", language: basetypes.LanguageJavaScript},
		{name: "kotlin", dir: "kotlin", language: basetypes.LanguageKotlin},
		{name: "php", dir: "php", language: basetypes.LanguagePHP},
		{name: "python", dir: "python", language: basetypes.LanguagePython},
		{name: "rust", dir: "rust", language: basetypes.LanguageRust},
		{name: "typescript", dir: "ts", language: basetypes.LanguageTypeScript},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parserGraph := graph_memory.New()
			parseTestdataLanguage(t, parserGraph, easyFixturePath(tc.dir), tc.language)
			parserEdges := indexerGoCloneEdges(graph_testutil.AllEdges(t, context.Background(), parserGraph))
			resolvedEdges := indexLanguageWithResolver(t, easyFixturePath(tc.dir))
			diff := indexerGoDiffEdges(parserEdges, resolvedEdges)
			summary := indexerGoSummarizeEdges(diff)
			writeLanguageDiffArtifacts(t, outDir, tc.name, parserEdges, resolvedEdges, diff, summary)
			require.NotEmpty(t, parserEdges)
			require.NotEmpty(t, resolvedEdges)
			requireResolvedQualityBudget(t, tc.name, resolvedEdges)
			if tc.name == "cs" {
				requireNoGeneratedCSharpEdges(t, resolvedEdges)
			}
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
		resolveRustDiffFixtureRoots(res.Nodes)
		graph_testutil.MaterializeParserNodes(res.Nodes)
		require.NoError(t, g.AddBatchContext(context.Background(), res.Nodes, res.Edges))
	}
}

// resolveRustDiffFixtureRoots resolves parser markers for fixtures that intentionally bypass Indexer.
func resolveRustDiffFixtureRoots(nodes []*basetypes.Node) {
	for _, node := range nodes {
		if node == nil || node.Language != basetypes.LanguageRust {
			continue
		}
		_, logicalPath := indexerlanguage.ResolveRustCodeUnit(node)
		boundaries := callable.AccessBoundaries(node)
		for index := range boundaries {
			if boundaries[index].Scope == basetypes.AccessScopeDirectorySubtree {
				boundaries[index].Root = indexerlanguage.ResolveRustAccessRoot(node, logicalPath, boundaries[index].Root)
			}
		}
		callable.SetAccessBoundaries(node, boundaries)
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
	cfg := newTestdataIndexerConfig()
	idx, err := indexer.New(g, reg, cfg, nil)
	require.NoError(t, err)
	defer func() { _ = idx.Close() }()
	res, err := idx.IndexCtx(t.Context(), root)
	require.NoError(t, err)
	require.NotNil(t, res)
	return indexerGoCloneEdges(graph_testutil.AllEdges(t, context.Background(), idx.Graph()))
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
	writeJSONArtifact(t, filepath.Join(outDir, "testdata-"+lang+"-indexer-quality.json"), buildEdgeQualitySummary(lang, resolvedEdges))
}
func writeJSONArtifact(t *testing.T, path string, value any) {
	t.Helper()
	if edges, ok := value.([]*basetypes.Edge); ok {
		value = edgeReports(edges)
	}
	raw, err := json.MarshalIndent(value, "", "  ")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, raw, 0o644))
}

// requireNoGeneratedCSharpEdges verifies that the C# resolved index result does not include build output directories.
func requireNoGeneratedCSharpEdges(t *testing.T, edges []*basetypes.Edge) {
	t.Helper()
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		sourceFile := filepath.ToSlash(edge.SourceFile)
		require.NotContains(t, sourceFile, "obj/Debug", "generated C# obj output must not be indexed")
		require.NotContains(t, sourceFile, "bin/Debug", "generated C# bin output must not be indexed")
	}
}
