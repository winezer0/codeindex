package indexer_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/precontext/pkgindex"
	"github.com/winezer0/parser/tsmgr"
)

type vulnDemoFixtureSnapshot struct {
	once   sync.Once
	graph  *graph_memory.Graph
	result *indexer.IndexResult
	err    error
}

var vulnDemoFixtureSnapshots sync.Map

type fixtureTimingHandler struct{ t *testing.T }

func (handler *fixtureTimingHandler) Enabled(context.Context, slog.Level) bool {
	return os.Getenv("MGCODESEC_TEST_TIMINGS") == "1"
}

func (handler *fixtureTimingHandler) Handle(_ context.Context, record slog.Record) error {
	if !handler.Enabled(context.Background(), record.Level) {
		return nil
	}
	attributes := make(map[string]slog.Value, record.NumAttrs())
	record.Attrs(func(attribute slog.Attr) bool {
		attributes[attribute.Key] = attribute.Value.Resolve()
		return true
	})
	if record.Message == "indexer phase completed" {
		handler.t.Logf("INDEXER_TEST_PHASE phase=%s elapsed_ms=%d", attributes["phase"].String(), attributes["elapsed_ms"].Int64())
	}
	if record.Message == "indexer phase1 breakdown" {
		handler.t.Logf("INDEXER_TEST_PHASE phase=phase1_breakdown files=%d read_ms=%d language_ms=%d extract_ms=%d post_process_ms=%d graph_write_ms=%d pool_wait_ms=%d ipc_ms=%d parser_cpu_ms=%d",
			attributes["files"].Int64(), attributes["read_ms"].Int64(), attributes["language_ms"].Int64(), attributes["extract_ms"].Int64(),
			attributes["post_process_ms"].Int64(), attributes["graph_write_ms"].Int64(), attributes["pool_wait_ms"].Int64(), attributes["ipc_ms"].Int64(), attributes["parser_cpu_ms"].Int64())
	}
	return nil
}

func (handler *fixtureTimingHandler) WithAttrs([]slog.Attr) slog.Handler { return handler }
func (handler *fixtureTimingHandler) WithGroup(string) slog.Handler      { return handler }

func fixtureTestLogger(t *testing.T) *slog.Logger {
	if os.Getenv("MGCODESEC_TEST_TIMINGS") != "1" {
		return nil
	}
	return slog.New(&fixtureTimingHandler{t: t})
}

// testObservationsEnabled gates large diagnostic snapshots behind an explicit opt-in.
func testObservationsEnabled() bool {
	return os.Getenv("MGCODESEC_TEST_OBSERVATIONS") == "1"
}

func TestVulnDemoFixtureCacheKey(t *testing.T) {
	cfg := DefaultConfig()
	key, cacheable := vulnDemoFixtureCacheKey("typescript-render-flow", cfg)
	if !cacheable || key == "" {
		t.Fatal("default fixture config must be cacheable")
	}
	cfg.MaxWorkers++
	changedKey, cacheable := vulnDemoFixtureCacheKey("typescript-render-flow", cfg)
	if !cacheable || key == changedKey {
		t.Fatal("worker configuration must participate in the fixture cache key")
	}
	cfg.Progress = func(indexer.IndexProgress) {}
	if _, cacheable := vulnDemoFixtureCacheKey("typescript-render-flow", cfg); cacheable {
		t.Fatal("progress callbacks must disable fixture caching")
	}
	if _, cacheable := vulnDemoFixtureCacheKey("one-off-fixture", DefaultConfig()); cacheable {
		t.Fatal("one-off fixtures must not be retained for the test process lifetime")
	}
}

func TestVulnDemoFixtureGraphsAreIsolated(t *testing.T) {
	cfg := DefaultConfig()
	first, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", cfg)
	second, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", cfg)
	nodes, err := first.AllNodesContext(t.Context())
	if err != nil || len(nodes) == 0 {
		t.Fatalf("read first fixture graph nodes: count=%d err=%v", len(nodes), err)
	}
	removed, _, err := first.RemoveNodesByIDContext(t.Context(), []string{nodes[0].ID})
	if err != nil || removed != 1 {
		t.Fatalf("mutate first fixture graph: removed=%d err=%v", removed, err)
	}
	if got, err := second.GetNodeContext(t.Context(), nodes[0].ID); err != nil {
		t.Fatalf("read second fixture graph: %v", err)
	} else if got == nil {
		t.Fatal("removing a node from one fixture graph changed the other graph")
	}
}

// RepoFixture builds a temporary repository for testing.
type RepoFixture struct {
	files    map[string]string
	goMod    string
	tsConfig string
}

// NewRepoFixture creates an empty fixture.
func NewRepoFixture() *RepoFixture {
	return &RepoFixture{
		files: make(map[string]string),
	}
}

// AddFile adds a file to the fixture.
func (f *RepoFixture) AddFile(relPath, content string) *RepoFixture {
	f.files[relPath] = content
	return f
}

// AddGoFiles adds Go files in batch.
func (f *RepoFixture) AddGoFiles(files map[string]string) *RepoFixture {
	for path, content := range files {
		f.files[path] = content
	}
	return f
}

// SetGoMod sets the go.mod content.
func (f *RepoFixture) SetGoMod(modulePath string) *RepoFixture {
	f.goMod = "module " + modulePath + "\ngo 1.21\n"
	return f
}

// SetTSConfig sets the tsconfig.json content.
func (f *RepoFixture) SetTSConfig(content string) *RepoFixture {
	f.tsConfig = content
	return f
}

// Write writes the fixture to a temporary directory and returns the root path.
func (f *RepoFixture) Write(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if f.goMod != "" {
		writeFile(t, dir, "go.mod", f.goMod)
	}
	if f.tsConfig != "" {
		writeFile(t, dir, "tsconfig.json", f.tsConfig)
	}
	for relPath, content := range f.files {
		writeFile(t, dir, relPath, content)
	}
	return dir
}

// NewIndexerForTest creates an Indexer instance for testing.
func NewIndexerForTest(t *testing.T, cfg indexer.IndexConfig) (*indexer.Indexer, *graph_memory.Graph) {
	t.Helper()
	cfg.EnableSemanticPhase = false
	g := graph_memory.New()
	reg := tsmgr.NewRegistry()
	reg.RegisterAllWithOptions(cfg.ParserOptions)
	idx, err := indexer.New(g, reg, cfg, fixtureTestLogger(t))
	if err != nil {
		t.Fatalf("failed to create indexer: %v", err)
	}
	return idx, g
}

// IndexFixture executes the complete IndexCtx pipeline and returns the result.
func IndexFixture(t *testing.T, fixture *RepoFixture, cfg indexer.IndexConfig) (*graph_memory.Graph, *indexer.Indexer, *indexer.IndexResult) {
	t.Helper()
	dir := fixture.Write(t)
	idx, g := NewIndexerForTest(t, cfg)
	t.Cleanup(func() {
		_ = idx.Close()
	})
	res, err := idx.IndexCtx(t.Context(), dir)
	if err != nil {
		t.Fatalf("IndexCtx failed: %v", err)
	}
	return g, idx, res
}

// IndexSemanticFixture executes the complete pipeline with built-in semantic providers enabled.
func IndexSemanticFixture(t *testing.T, fixture *RepoFixture) (*graph_memory.Graph, *indexer.Indexer, *indexer.IndexResult) {
	t.Helper()
	dir := fixture.Write(t)
	cfg := indexer.DefaultConfig()
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.CrashIsolation = false
	graph := graph_memory.New()
	registry := tsmgr.NewRegistry()
	registry.RegisterAll()
	idx, err := indexer.New(graph, registry, cfg, nil)
	if err != nil {
		t.Fatalf("create semantic indexer: %v", err)
	}
	t.Cleanup(func() { _ = idx.Close() })
	result, err := idx.IndexCtx(t.Context(), dir)
	if err != nil {
		t.Fatalf("semantic IndexCtx failed: %v", err)
	}
	return graph, idx, result
}

// IndexVulnDemoFixture returns an isolated graph indexed from a repository fixture.
// Repeated read-only cases reuse an immutable snapshot and receive a deep graph clone.
// The indexer is non-nil only when this call builds the snapshot; lifecycle tests use the fresh helper.
func IndexVulnDemoFixture(t *testing.T, relativePath string, cfg indexer.IndexConfig) (*graph_memory.Graph, *indexer.Indexer, *indexer.IndexResult) {
	t.Helper()
	key, cacheable := vulnDemoFixtureCacheKey(relativePath, cfg)
	if !cacheable {
		return indexVulnDemoFixtureFresh(t, relativePath, cfg)
	}
	value, _ := vulnDemoFixtureSnapshots.LoadOrStore(key, &vulnDemoFixtureSnapshot{})
	snapshot := value.(*vulnDemoFixtureSnapshot)
	var graph *graph_memory.Graph
	var idx *indexer.Indexer
	var result *indexer.IndexResult
	builtHere := false
	snapshot.once.Do(func() {
		builtHere = true
		defer func() {
			if snapshot.graph == nil && snapshot.err == nil {
				snapshot.err = fmt.Errorf("fixture snapshot initialization failed for %q", relativePath)
			}
		}()
		graph, idx, result = indexVulnDemoFixtureFresh(t, relativePath, cfg)
		cachedGraph, err := graph.CloneContext(t.Context())
		if err != nil {
			snapshot.err = fmt.Errorf("clone fixture graph %q: %w", relativePath, err)
			return
		}
		cachedResult, err := cloneFixtureIndexResult(result)
		if err != nil {
			snapshot.err = fmt.Errorf("clone fixture result %q: %w", relativePath, err)
			return
		}
		snapshot.graph = cachedGraph
		snapshot.result = cachedResult
	})
	if snapshot.err != nil {
		t.Fatalf("prepare fixture snapshot: %v", snapshot.err)
	}
	if builtHere {
		return graph, idx, result
	}
	cloned, err := snapshot.graph.CloneContext(t.Context())
	if err != nil {
		t.Fatalf("clone cached fixture graph %q: %v", relativePath, err)
	}
	clonedResult, err := cloneFixtureIndexResult(snapshot.result)
	if err != nil {
		t.Fatalf("clone cached fixture result %q: %v", relativePath, err)
	}
	return cloned, nil, clonedResult
}

// vulnDemoFixtureCacheKey identifies configurations safe to share as immutable test snapshots.
func vulnDemoFixtureCacheKey(relativePath string, cfg indexer.IndexConfig) (string, bool) {
	// These are the measured high-fan-out read-only fixtures; do not retain one-off graphs.
	switch relativePath {
	case "typescript-render-flow", "go-flow", "rust-flow", "csharp-flow", "cpp-flow", "receiver-flow/python":
	default:
		return "", false
	}
	if cfg.Progress != nil || cfg.ProgressPublisher != nil {
		return "", false
	}
	defaultProviderType := fmt.Sprintf("%T", indexer.DefaultConfig().BuildIdentityProvider)
	providerType := fmt.Sprintf("%T", cfg.BuildIdentityProvider)
	if cfg.BuildIdentityProvider != nil && providerType != defaultProviderType {
		return "", false
	}
	cfg.BuildIdentityProvider = nil
	cfg.Progress = nil
	cfg.ProgressPublisher = nil
	return relativePath + "\x00" + providerType + "\x00" + fmt.Sprintf("%#v", cfg), true
}

// cloneFixtureIndexResult returns a detached result for each test case.
func cloneFixtureIndexResult(source *indexer.IndexResult) (*indexer.IndexResult, error) {
	if source == nil {
		return nil, nil
	}
	encoded, err := json.Marshal(source)
	if err != nil {
		return nil, err
	}
	var cloned indexer.IndexResult
	if err := json.Unmarshal(encoded, &cloned); err != nil {
		return nil, err
	}
	return &cloned, nil
}

// indexVulnDemoFixtureFresh performs an uncached full IndexCtx run.
func indexVulnDemoFixtureFresh(t *testing.T, relativePath string, cfg indexer.IndexConfig) (*graph_memory.Graph, *indexer.Indexer, *indexer.IndexResult) {
	t.Helper()
	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("failed to locate indexer fixture helper")
	}
	root := filepath.Join(filepath.Dir(currentFile), "..", "..", "vulndemo", "others", relativePath)
	idx, graph := NewIndexerForTest(t, cfg)
	t.Cleanup(func() { _ = idx.Close() })
	result, err := idx.IndexCtx(t.Context(), root)
	if err != nil {
		t.Fatalf("IndexCtx failed: %v", err)
	}
	return graph, idx, result
}

// DefaultConfig returns a ready-to-use test configuration (with external dependencies disabled).
func DefaultConfig() indexer.IndexConfig {
	cfg := indexer.DefaultConfig()
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.EnableSemanticPhase = false
	cfg.CrashIsolation = false
	return cfg
}

// Ensure packageindex import is used.
var _ = pkgindex.NewPackageIndex
