package indexer_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/qualitybaseline"
	"github.com/winezer0/codeindex/scope"
)

type importBaselineReader interface {
	graph_store.ContextSnapshotReader
	graph_store.ScopedImportBindingSnapshotReader
}

func TestReindexFilesContextPreservesImportBaseline(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "src"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "src", "lib.ts"), []byte("export function Run() {}\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "src", "barrel.ts"), []byte("export { Run } from './lib';\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "src", "main.ts"), []byte("import { Run } from './barrel'; function Main() { Run(); }\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tsconfig.json"), []byte(`{"compilerOptions":{"target":"ES2020"},"include":["src"]}`), 0644))
	idx, graph := NewIndexerForTest(t, indexer.DefaultConfig())
	defer idx.Close()
	_, err := idx.IndexCtx(t.Context(), dir)
	require.NoError(t, err)
	fileNodes := graph_testutil.FileNodes(t, t.Context(), graph, "src/main.ts")
	require.NotEmpty(t, fileNodes)
	codeScope := scope.CodeScope{
		WorkspaceID: fileNodes[0].WorkspaceID,
		RepoPrefix:  fileNodes[0].RepoPrefix,
		ProjectID:   fileNodes[0].ProjectID,
		ScopeID:     fileNodes[0].ScopeID,
	}
	full := readImportBaseline(t, graph, codeScope)

	_, err = idx.ReindexFilesContext(t.Context(), dir, []string{"src/lib.ts"})
	require.NoError(t, err)
	require.Equal(t, full, readImportBaseline(t, graph, codeScope))
}

func readImportBaseline(t *testing.T, reader importBaselineReader, codeScope scope.CodeScope) qualitybaseline.ImportBaseline {
	t.Helper()
	nodes, err := reader.AllNodesContext(t.Context())
	require.NoError(t, err)
	edges, err := reader.AllEdgesContext(t.Context())
	require.NoError(t, err)
	bindings, err := reader.ListAllImportBindingsInScopeContext(t.Context(), codeScope)
	require.NoError(t, err)
	return qualitybaseline.SummarizeImports(nodes, edges, bindings)
}

func TestInvalidateFilesContextRemovesGraphAndImportState(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/incremental\ngo 1.21\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "lib.go"), []byte("package sample\nfunc Run() {}\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte("package sample\nimport \"example.com/incremental\"\nfunc Main() { Run() }\n"), 0644))
	idx, graph := NewIndexerForTest(t, indexer.DefaultConfig())
	defer idx.Close()
	_, err := idx.IndexCtx(t.Context(), dir)
	require.NoError(t, err)
	require.NotEmpty(t, graph_testutil.FileNodes(t, context.Background(), graph, "main.go"))
	require.NotEmpty(t, graph_testutil.FileNodes(t, context.Background(), graph, "lib.go"))
	result, err := idx.InvalidateFilesContext(t.Context(), dir, []string{
		filepath.Join(dir, "lib.go"),
		"main.go",
		"main.go",
	})
	require.NoError(t, err)
	require.Equal(t, []string{"lib.go", "main.go"}, result.Files)
	require.NotZero(t, result.NodesRemoved)
	require.NotZero(t, result.EdgesRemoved)
	require.Empty(t, graph_testutil.FileNodes(t, context.Background(), graph, "main.go"))
	require.Empty(t, graph_testutil.FileNodes(t, context.Background(), graph, "lib.go"))
}
func TestExpandIncrementalDependentsUsesExactRelativeImports(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "src"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "src", "lib.ts"), []byte("export function Run() {}\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "src", "middle.ts"), []byte("import { Run } from './lib'; export function Middle() { Run(); }\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "src", "main.ts"), []byte("import { Middle } from './middle'; export function Main() { Middle(); }\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tsconfig.json"), []byte(`{"compilerOptions":{"target":"ES2020"},"include":["src"]}`), 0644))
	idx, _ := NewIndexerForTest(t, indexer.DefaultConfig())
	defer idx.Close()
	_, err := idx.IndexCtx(t.Context(), dir)
	require.NoError(t, err)
	got, err := idx.ExpandIncrementalDependentsContext(t.Context(), dir, []string{"src/lib.ts"})
	require.NoError(t, err)
	require.Equal(t, []string{"src/lib.ts", "src/main.ts", "src/middle.ts"}, got)
}
func TestExpandIncrementalDependentsIncludesReExportBarrels(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "src"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "src", "lib.ts"), []byte("export function Run() {}\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "src", "barrel.ts"), []byte("export { Run } from './lib';\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "src", "main.ts"), []byte("import { Run } from './barrel'; function Main() { Run(); }\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tsconfig.json"), []byte(`{"compilerOptions":{"target":"ES2020"},"include":["src"]}`), 0644))
	idx, _ := NewIndexerForTest(t, indexer.DefaultConfig())
	defer idx.Close()
	_, err := idx.IndexCtx(t.Context(), dir)
	require.NoError(t, err)
	got, err := idx.ExpandIncrementalDependentsContext(t.Context(), dir, []string{"src/lib.ts"})
	require.NoError(t, err)
	require.Equal(t, []string{"src/barrel.ts", "src/lib.ts", "src/main.ts"}, got)
}
func TestExpandIncrementalDependentsIncludesSamePackageFiles(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/incremental\ngo 1.21\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "lib.go"), []byte("package sample\nfunc Run() {}\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte("package sample\nfunc Main() { Run() }\n"), 0644))
	idx, _ := NewIndexerForTest(t, indexer.DefaultConfig())
	defer idx.Close()
	_, err := idx.IndexCtx(t.Context(), dir)
	require.NoError(t, err)
	got, err := idx.ExpandIncrementalDependentsContext(t.Context(), dir, []string{"lib.go"})
	require.NoError(t, err)
	require.Equal(t, []string{"lib.go", "main.go"}, got)
}
func TestReindexFilesContextPublishesOnlyAfterStagingCompletes(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/incremental\ngo 1.21\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "lib.go"), []byte("package sample\nfunc Run() {}\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte("package sample\nfunc Main() { Run() }\n"), 0644))
	idx, graph := NewIndexerForTest(t, indexer.DefaultConfig())
	defer idx.Close()
	_, err := idx.IndexCtx(t.Context(), dir)
	require.NoError(t, err)
	require.NotEmpty(t, graph_testutil.FileNodes(t, context.Background(), graph, "lib.go"))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "lib.go"), []byte("package sample\nfunc RunV2() {}\n"), 0644))
	result, err := idx.ReindexFilesContext(t.Context(), dir, []string{"lib.go"})
	require.NoError(t, err)
	require.NotNil(t, result)
	libNodes := graph_testutil.FileNodes(t, context.Background(), graph, "lib.go")
	var names []string
	for _, node := range libNodes {
		names = append(names, node.Name)
	}
	require.Contains(t, names, "RunV2")
	require.NotContains(t, names, "Run")
}
func TestReindexFilesContextRemovesDeletedFiles(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/incremental\ngo 1.21\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "lib.go"), []byte("package sample\nfunc Run() {}\n"), 0644))
	idx, graph := NewIndexerForTest(t, indexer.DefaultConfig())
	defer idx.Close()
	_, err := idx.IndexCtx(t.Context(), dir)
	require.NoError(t, err)
	require.NotEmpty(t, graph_testutil.FileNodes(t, t.Context(), graph, "lib.go"))
	require.NoError(t, os.Remove(filepath.Join(dir, "lib.go")))
	_, err = idx.ReindexFilesContext(t.Context(), dir, []string{"lib.go"})
	require.NoError(t, err)
	require.Empty(t, graph_testutil.FileNodes(t, t.Context(), graph, "lib.go"))
}
func TestReindexCurrentFilesContextUsesPersistedMtimes(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/incremental\ngo 1.21\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "lib.go"), []byte("package sample\nfunc Run() {}\n"), 0644))
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "graph.sqlite"))
	require.NoError(t, err)
	defer store.Close()
	cfg := indexer.DefaultConfig()
	cfg.SemanticEnrichmentEnabled = false
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.CrashIsolation = false
	idx, err := indexer.New(store, indexer.NewRegistry(), cfg, nil)
	require.NoError(t, err)
	defer idx.Close()
	_, err = idx.IndexCtx(t.Context(), dir)
	require.NoError(t, err)
	result, err := idx.ReindexCurrentFilesContext(t.Context(), dir)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "lib.go"), []byte("package sample\nfunc RunV2() {}\n"), 0644))
	_, err = idx.ReindexCurrentFilesContext(t.Context(), dir)
	require.NoError(t, err)
	nodes := graph_testutil.FileNodes(t, t.Context(), store, "lib.go")
	var names []string
	for _, node := range nodes {
		names = append(names, node.Name)
	}
	require.Contains(t, names, "RunV2")
	require.NotContains(t, names, "Run")
}
