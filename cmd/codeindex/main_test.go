package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
)

// ── Helpers ─────────────────────────────────────────────────────────────────
func makeGoFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, dir, "go.mod", "module example.com/test\ngo 1.21\n")
	writeFile(t, dir, "main.go", `package main
import "fmt"
type Greeter interface { Greet(name string) string }
type HelloGreeter struct{}
func (h HelloGreeter) Greet(name string) string { return fmt.Sprintf("Hello, %s!", name) }
func SayHello(g Greeter, name string) string { return g.Greet(name) }
func main() { g := HelloGreeter{}; result := SayHello(g, "World"); fmt.Println(result) }
`)
	return dir
}
func makeMultiFileFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, dir, "go.mod", "module example.com/multifile\ngo 1.21\n")
	writeFile(t, dir, "main.go", `package main; import "fmt"; func main() {}`)
	writeFile(t, dir, "calc.go", `package main; type Calculator struct{}; func NewCalculator() *Calculator { return &Calculator{} }; func (c *Calculator) Add(a, b int) int { return a + b }`)
	writeFile(t, dir, "utils/helper.go", `package utils; func Double(x int) int { return x * 2 }`)
	return dir
}
func makeWorkspaceFixture(t *testing.T) (root, frontendDir, backendDir string) {
	t.Helper()
	root = t.TempDir()
	writeFile(t, root, "package.json", `{"name": "workspace-root", "workspaces": ["packages/*"]}`)
	frontendDir = filepath.Join(root, "packages", "frontend")
	writeFile(t, frontendDir, "package.json", `{"name": "frontend", "version": "1.0.0"}`)
	writeFile(t, frontendDir, "main.go", `package main; func StartFrontend() string { return "frontend running" }`)
	backendDir = filepath.Join(root, "packages", "backend")
	writeFile(t, backendDir, "package.json", `{"name": "backend", "version": "1.0.0"}`)
	writeFile(t, backendDir, "main.go", `package main; func StartBackend() string { return "backend running" }`)
	return
}
func writeFile(t *testing.T, dir, relPath, content string) {
	t.Helper()
	path := filepath.Join(dir, relPath)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0644))
}
func testIndexer(t *testing.T, g *graph_memory.Graph, prefix string) *indexer.Indexer {
	t.Helper()
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()
	cfg := indexer.DefaultConfig()
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.EnableSemanticPhase = false
	cfg.CrashIsolation = false
	cfg.RepoPrefix = prefix
	idx, err := indexer.New(g, reg, cfg, nil)
	require.NoError(t, err)
	return idx
}

// ── Core Indexing Tests ────────────────────────────────────────────────────
func TestIndexGoRepo(t *testing.T) {
	dir := makeGoFixture(t)
	g := graph_memory.New()
	idx := testIndexer(t, g, "example.com/test")
	defer idx.Close()
	result, err := idx.IndexCtx(context.Background(), dir)
	require.NoError(t, err)
	assert.Greater(t, result.NodeCount, 0)
	assert.Greater(t, result.EdgeCount, 0)
	assert.Greater(t, result.FileCount, 0)
	assert.Greater(t, result.DurationMs, int64(0))
}
func TestIndexMultiFileRepo(t *testing.T) {
	dir := makeMultiFileFixture(t)
	g := graph_memory.New()
	idx := testIndexer(t, g, "example.com/multifile")
	defer idx.Close()
	result, err := idx.IndexCtx(context.Background(), dir)
	require.NoError(t, err)
	assert.Greater(t, result.NodeCount, 5)
	assert.Greater(t, result.EdgeCount, 0)
	assert.GreaterOrEqual(t, result.FileCount, 3)
	hasFunc, hasFile := false, false
	for _, n := range graph_testutil.AllNodes(t, context.Background(), g) {
		if n == nil {
			continue
		}
		if n.Kind == basetypes.KindFunction || n.Kind == basetypes.KindMethod {
			hasFunc = true
		}
		if n.Kind == basetypes.KindFile {
			hasFile = true
		}
	}
	assert.True(t, hasFunc)
	assert.True(t, hasFile)
}

// ── Auto-Discovery Tests ───────────────────────────────────────────────────
func TestAutoDiscoverPrefix(t *testing.T) {
	dir := makeGoFixture(t)
	ctx := precontext.Scan(precontext.ScanInput{RootPath: dir})
	assert.Equal(t, "example.com/test|.", ctx.Repo.RepoPrefix)
}
func TestAutoDiscoverFallbackDirname(t *testing.T) {
	dir := t.TempDir()
	ctx := precontext.Scan(precontext.ScanInput{RootPath: dir})
	assert.Equal(t, filepath.Base(dir)+"|.", ctx.Repo.RepoPrefix)
}
func TestWorkspaceDetection(t *testing.T) {
	dir, frontendDir, backendDir := makeWorkspaceFixture(t)
	layout := precontext.ScanLayout(precontext.ScanInput{RootPath: dir})
	assert.True(t, layout.IsWorkspace)
	require.Len(t, layout.Repos, 2)
	prefixes := map[string]string{}
	for _, r := range layout.Repos {
		prefixes[r.Repo.RootPath] = r.Repo.RepoPrefix
	}
	assert.Equal(t, "frontend|packages/frontend", prefixes[frontendDir])
	assert.Equal(t, "backend|packages/backend", prefixes[backendDir])
	for _, r := range layout.Repos {
		assert.Equal(t, filepath.Base(dir), r.Repo.WorkspaceID)
	}
}
func TestExplicitPrefixOverridesAutoDetect(t *testing.T) {
	dir := makeGoFixture(t)
	// Auto-discovery → module path from go.mod
	autoCtx := precontext.Scan(precontext.ScanInput{RootPath: dir})
	assert.Equal(t, "example.com/test|.", autoCtx.Repo.RepoPrefix)
	// Simulate user explicitly passing repo-prefix
	explicit := "my-custom-prefix"
	layout := precontext.ScanLayout(precontext.ScanInput{RootPath: dir, RepoPrefix: explicit})
	require.Len(t, layout.Repos, 1)
	assert.Equal(t, explicit+"|.", layout.Repos[0].Repo.RepoPrefix)
}

// ── JSON Output Tests ──────────────────────────────────────────────────────
func TestOutputJSON_Marshal(t *testing.T) {
	dir := makeGoFixture(t)
	g := graph_memory.New()
	idx := testIndexer(t, g, "example.com/test")
	defer idx.Close()
	result, err := idx.IndexCtx(context.Background(), dir)
	require.NoError(t, err)
	out := indexOutput{
		Summary: indexSummary{
			NodeCount:  result.NodeCount,
			EdgeCount:  result.EdgeCount,
			FileCount:  result.FileCount,
			DurationMs: result.DurationMs,
			Resolution: result.Resolution,
		},
	}
	for _, n := range graph_testutil.AllNodes(t, context.Background(), g) {
		if n == nil {
			continue
		}
		out.Nodes = append(out.Nodes, nodeOutput{ID: n.ID, Kind: string(n.Kind), Name: n.Name, FilePath: n.FilePath})
	}
	for _, e := range graph_testutil.AllEdges(t, context.Background(), g) {
		if e == nil {
			continue
		}
		out.Edges = append(out.Edges, edgeOutput{From: e.From, To: e.To, Kind: string(e.Kind)})
	}
	data, err := json.MarshalIndent(&out, "", "  ")
	require.NoError(t, err)
	assert.Contains(t, string(data), "\"summary\"")
	assert.Contains(t, string(data), "\"nodes\"")
	var decoded indexOutput
	require.NoError(t, json.Unmarshal(data, &decoded))
	assert.Equal(t, out.Summary.NodeCount, decoded.Summary.NodeCount)
	assert.Equal(t, out.Summary.Resolution.TotalRelations, decoded.Summary.Resolution.TotalRelations)
	assert.Equal(t, len(out.Nodes), len(decoded.Nodes))
}
func TestEdgeOutputIncludesOriginEvidence(t *testing.T) {
	edge := &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative, Meta: map[string]any{
		basetypes.MetaSemanticSource: "java-lsp",
		basetypes.MetaResolverReason: "speculative_dispatch",
	}}
	got := edgeOutputFromEdge(edge)
	assert.Equal(t, 0.2, got.OriginScore)
	assert.Equal(t, "java-lsp", got.SemanticSource)
	assert.Equal(t, "speculative_dispatch", got.ResolverReason)
	assert.True(t, got.Speculative)
}
func TestOutputJSON_File(t *testing.T) {
	dir := makeGoFixture(t)
	g := graph_memory.New()
	idx := testIndexer(t, g, "example.com/test")
	defer idx.Close()
	result, err := idx.IndexCtx(context.Background(), dir)
	require.NoError(t, err)
	outDir := t.TempDir()
	outPath := filepath.Join(outDir, "result.json")
	require.NoError(t, outputJSON(g, result, cliArgs{outFile: outPath}))
	info, err := os.Stat(outPath)
	require.NoError(t, err)
	assert.Greater(t, info.Size(), int64(0))
	data, err := os.ReadFile(outPath)
	require.NoError(t, err)
	var decoded indexOutput
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.NotNil(t, decoded.NodeRefScope)
	assert.NotEmpty(t, decoded.NodeRefScope.Namespace)
	assert.NotEmpty(t, decoded.NodeRefScope.Snapshot)
	refs := make(map[string]bool, len(decoded.Nodes))
	for _, node := range decoded.Nodes {
		assert.Regexp(t, `^N[1-9A-Z][0-9A-Z]*$`, node.NodeRef)
		assert.False(t, refs[node.NodeRef], "duplicate node reference %s", node.NodeRef)
		refs[node.NodeRef] = true
	}
	assert.Greater(t, decoded.Summary.NodeCount, 0)
	assert.Equal(t, decoded.Summary.NodeCount, decoded.Summary.GraphInvariants.NodeCount)
	assert.Equal(t, decoded.Summary.EdgeCount, decoded.Summary.GraphInvariants.EdgeCount)
}
func TestOutputJSON_DefaultPath(t *testing.T) {
	assert.Equal(t, "codeindex.json", jsonOutputPath(""))
	assert.Equal(t, "custom.json", jsonOutputPath("custom.json"))
}
func TestOutputJSON_FileWithoutConsoleOutput(t *testing.T) {
	dir := makeGoFixture(t)
	g := graph_memory.New()
	idx := testIndexer(t, g, "example.com/test")
	defer idx.Close()
	result, err := idx.IndexCtx(context.Background(), dir)
	require.NoError(t, err)
	outPath := filepath.Join(t.TempDir(), "codeindex.json")
	require.NoError(t, outputJSON(g, result, cliArgs{outFile: outPath}))
	info, statErr := os.Stat(outPath)
	require.NoError(t, statErr)
	assert.Greater(t, info.Size(), int64(0))
}

// ── SQLite Output Tests ────────────────────────────────────────────────────
func TestOutputSQLite(t *testing.T) {
	dir := makeGoFixture(t)
	outDir := t.TempDir()
	dbPath := filepath.Join(outDir, "test.sqlite")
	store, err := graph_sqlite.Open(dbPath)
	require.NoError(t, err)
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()
	cfg := indexer.DefaultConfig()
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.EnableSemanticPhase = false
	cfg.CrashIsolation = false
	cfg.RepoPrefix = "example.com/test"
	idx, err := indexer.New(store, reg, cfg, nil)
	require.NoError(t, err)
	result, err := idx.IndexCtx(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, idx.Close())
	require.NoError(t, outputSQLite(t.Context(), store, result))
	reader, err := graph_sqlite.OpenReadOnly(dbPath)
	require.NoError(t, err)
	defer func() { require.NoError(t, reader.Close()) }()
	assert.Greater(t, graph_testutil.NodeCount(t, context.Background(), reader), 0)
	assert.Greater(t, graph_testutil.EdgeCount(t, context.Background(), reader), 0)
	require.NoError(t, store.Close())
	require.NoError(t, reg.Close())
	info, err := os.Stat(dbPath)
	require.NoError(t, err)
	assert.Greater(t, info.Size(), int64(0))
}

// ── buildConfig Tests ──────────────────────────────────────────────────────
func TestBuildConfig(t *testing.T) {
	repo := &precontext.Context{Repo: precontext.RepoContext{RootPath: "/r", RepoPrefix: "my-org/repo", WorkspaceID: "ws"}}
	args := cliArgs{workers: 8}
	cfg := buildConfig(args, repo)
	assert.True(t, cfg.ExcludeTests, "test files are excluded by default")
	assert.Equal(t, 8, cfg.MaxWorkers)
	assert.Equal(t, "my-org/repo", cfg.RepoPrefix)
	assert.Equal(t, "ws", cfg.WorkspaceID)
	assert.False(t, cfg.EnableLSP, "LSP disabled by default")
	assert.False(t, cfg.EnableSCIP, "SCIP disabled by default")
	assert.False(t, cfg.EnableTSTypes, "TypeScript types disabled by default")
	assert.False(t, cfg.EnableGoAnalysis, "Go analysis disabled by default")
	assert.True(t, cfg.EnableStdlibCallableFallback, "stdlib callable fallback enabled by default")
	assert.False(t, cfg.CrashIsolation, "crash isolation disabled by default")
	assert.False(t, cfg.EnableSemanticPhase, "semantic enrichment disabled by default")
	assert.NotNil(t, cfg.Progress)
}

func TestBuildConfig_DisableStdlibCallableFallback(t *testing.T) {
	repo := &precontext.Context{Repo: precontext.RepoContext{RootPath: "/r"}}
	cfg := buildConfig(cliArgs{disableStdlibCallableFallback: true}, repo)
	assert.False(t, cfg.EnableStdlibCallableFallback)
}
func TestBuildConfig_IncludeTestFiles(t *testing.T) {
	repo := &precontext.Context{Repo: precontext.RepoContext{RootPath: "/r"}}
	cfg := buildConfig(cliArgs{includeTestFiles: true}, repo)
	assert.False(t, cfg.ExcludeTests, "include-test-files disables test exclusion")
}
func TestBuildConfig_GoAnalysisEnablesSemanticEnrichment(t *testing.T) {
	repo := &precontext.Context{Repo: precontext.RepoContext{RootPath: "/r"}}
	cfg := buildConfig(cliArgs{enableGoAnalysis: true}, repo)
	assert.True(t, cfg.EnableGoAnalysis)
	assert.True(t, cfg.EnableSemanticPhase)
}
func TestParseFlagsProgressMode(t *testing.T) {
	repo := t.TempDir()
	cases := []struct {
		name string
		arg  string
		want progressMode
	}{
		{name: "default auto", want: progressAuto},
		{name: "time only", arg: "time", want: progressTime},
		{name: "detailed", arg: "detail", want: progressDetail},
		{name: "disabled", arg: "off", want: progressOff},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := []string{"--repo", repo}
			if tc.arg != "" {
				args = append(args, "--progress", tc.arg)
			}
			got, err := parseFlags(args)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got.progress)
		})
	}
}
func TestBuildConfig_EnableFlags(t *testing.T) {
	repo := &precontext.Context{Repo: precontext.RepoContext{RootPath: "/r", RepoPrefix: "auto-prefix"}}
	args := cliArgs{workers: 4, enableLSP: true, enableSCIP: true, enableTSTypes: true, enableGoAnalysis: true, enableCrash: true}
	cfg := buildConfig(args, repo)
	assert.Equal(t, "auto-prefix", cfg.RepoPrefix)
	assert.Empty(t, cfg.WorkspaceID)
	assert.True(t, cfg.EnableLSP)
	assert.True(t, cfg.EnableSCIP)
	assert.True(t, cfg.EnableTSTypes)
	assert.True(t, cfg.EnableGoAnalysis)
	assert.True(t, cfg.CrashIsolation)
	assert.True(t, cfg.EnableSemanticPhase)
	assert.NotNil(t, cfg.Progress)
}
func TestParseFlagsSemanticProviders(t *testing.T) {
	repo := t.TempDir()
	cases := []struct {
		name string
		args []string
		want cliArgs
	}{
		{name: "defaults disabled", args: []string{"-r", repo}, want: cliArgs{repoPath: repo, format: formatJSON, workers: 0, logLevel: "info", logFormat: "LM"}},
		{name: "test files included", args: []string{"-r", repo, "--include-test-files"}, want: cliArgs{repoPath: repo, format: formatJSON, workers: 0, includeTestFiles: true, logLevel: "info", logFormat: "LM"}},
		{name: "providers enabled", args: []string{"-r", repo, "-t", "--go-analysis", "-s", "-l"}, want: cliArgs{repoPath: repo, format: formatJSON, workers: 0, enableTSTypes: true, enableGoAnalysis: true, enableSCIP: true, enableLSP: true, logLevel: "info", logFormat: "LM"}},
		{name: "logging configured", args: []string{"-r", repo, "--log-file", "run.log", "--log-level", "debug", "--log-format", "TLCM"}, want: cliArgs{repoPath: repo, format: formatJSON, workers: 0, logFile: "run.log", logLevel: "debug", logFormat: "TLCM"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseFlags(tc.args)
			require.NoError(t, err)
			assert.Equal(t, tc.want.repoPath, got.repoPath)
			assert.Equal(t, tc.want.format, got.format)
			assert.Equal(t, tc.want.workers, got.workers)
			assert.Equal(t, tc.want.enableTSTypes, got.enableTSTypes)
			assert.Equal(t, tc.want.enableSCIP, got.enableSCIP)
			assert.Equal(t, tc.want.enableLSP, got.enableLSP)
			assert.Equal(t, tc.want.includeTestFiles, got.includeTestFiles)
			assert.Equal(t, tc.want.logFile, got.logFile)
			assert.Equal(t, tc.want.logLevel, got.logLevel)
			assert.Equal(t, tc.want.logFormat, got.logFormat)
		})
	}
}
func TestResetSQLiteOutput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "codeindex.sqlite")
	for _, target := range []string{path, path + "-wal", path + "-shm"} {
		require.NoError(t, os.WriteFile(target, []byte("stale"), 0644))
	}
	require.NoError(t, resetSQLiteOutput(path))
	for _, target := range []string{path, path + "-wal", path + "-shm"} {
		_, err := os.Stat(target)
		assert.True(t, os.IsNotExist(err), "expected removed output %s", target)
	}
}

// ── runSingleRepo Integration Tests ────────────────────────────────────────
func TestRunSingleRepo(t *testing.T) {
	dir := makeGoFixture(t)
	repo := precontext.Scan(precontext.ScanInput{RootPath: dir})
	assert.Equal(t, "example.com/test|.", repo.Repo.RepoPrefix)
	args := cliArgs{format: formatJSON, workers: 4}
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()
	var logger *slog.Logger
	require.NoError(t, runSingleRepo(context.Background(), repo, args, logger, reg))
}

// ── runMultiRepo Integration Tests ─────────────────────────────────────────
func TestRunMultiRepo(t *testing.T) {
	dir, _, _ := makeWorkspaceFixture(t)
	layout := precontext.ScanLayout(precontext.ScanInput{RootPath: dir})
	require.True(t, layout.IsWorkspace)
	require.Len(t, layout.Repos, 2)
	outDir := t.TempDir()
	outPath := filepath.Join(outDir, "multi.sqlite")
	args := cliArgs{format: formatSQLite, outFile: outPath, workers: 4}
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()
	var logger *slog.Logger
	require.NoError(t, runMultiRepo(context.Background(), layout.Repos, args, logger, reg))
	info, err := os.Stat(outPath)
	require.NoError(t, err)
	assert.Greater(t, info.Size(), int64(0))
	original, err := os.ReadFile(outPath)
	require.NoError(t, err)
	args.outFile = filepath.Join(outPath, "invalid.sqlite")
	require.Error(t, runMultiRepo(t.Context(), layout.Repos, args, logger, reg))
	after, err := os.ReadFile(outPath)
	require.NoError(t, err)
	require.Equal(t, original, after)
}

// ── Edge Cases ─────────────────────────────────────────────────────────────
func TestEmptyRepoPath(t *testing.T) {
	layout := precontext.ScanLayout(precontext.ScanInput{})
	assert.Empty(t, layout.Repos)
	assert.Empty(t, layout.Errors)
}
func TestJSONOutputNilStore(t *testing.T) {
	result := &indexer.IndexResult{NodeCount: 0, EdgeCount: 0, FileCount: 0}
	err := outputJSON(graph_memory.New(), result, cliArgs{outFile: ""})
	assert.NoError(t, err)
}
func TestOutputJSON_WithRepoPrefix(t *testing.T) {
	dir := makeGoFixture(t)
	g := graph_memory.New()
	idx := testIndexer(t, g, "example.com/test")
	defer idx.Close()
	result, err := idx.IndexCtx(context.Background(), dir)
	require.NoError(t, err)
	outDir := t.TempDir()
	outPath := filepath.Join(outDir, "result.json")
	require.NoError(t, outputJSON(g, result, cliArgs{outFile: outPath}))
	data, err := os.ReadFile(outPath)
	require.NoError(t, err)
	assert.Contains(t, string(data), "example.com/test")
}
