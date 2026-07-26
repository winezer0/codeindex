package mcp_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/mcp"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

type sqliteCapabilitySpy struct {
	graph_store.Reader
	store          *graph_sqlite.Store
	fileSubgraphs  int
	reachability   int
	nodeFanQueries int
}

func (s *sqliteCapabilitySpy) GetFileSubGraph(path string) ([]*basetypes.Node, []*basetypes.Edge) {
	s.fileSubgraphs++
	return s.store.GetFileSubGraph(path)
}

func (s *sqliteCapabilitySpy) ReachableForwardByKinds(seeds []string, kinds []basetypes.EdgeKind) map[string]bool {
	s.reachability++
	return s.store.ReachableForwardByKinds(seeds, kinds)
}

func (s *sqliteCapabilitySpy) NodeFanCounts(ids []string, inKinds, outKinds []basetypes.EdgeKind) []graph_store.NodeFanRow {
	s.nodeFanQueries++
	return s.store.NodeFanCounts(ids, inKinds, outKinds)
}

func TestSQLiteIndexToMCPQueryCapabilities(t *testing.T) {
	root := t.TempDir()
	writeIntegrationFile(t, root, "go.mod", "module example.com/integration\ngo 1.21\n")
	writeIntegrationFile(t, root, "main.go", "package main\nfunc main() { Alpha() }\nfunc Alpha() { Beta() }\nfunc Beta() {}\n")

	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "graph.sqlite"))
	if err != nil {
		t.Fatalf("Open SQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	registry := tsmgr.NewRegistry()
	registry.RegisterAll()
	cfg := indexer.DefaultConfig()
	cfg.RepoPrefix = "integration"
	cfg.WorkspaceID = "integration-workspace"
	cfg.MaxWorkers = 1
	cfg.CrashIsolation = false
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.DisableSemanticEnrichment = true
	idx, err := indexer.New(store, registry, cfg, zap.NewNop())
	if err != nil {
		t.Fatalf("New indexer: %v", err)
	}
	result, err := idx.IndexCtx(t.Context(), root)
	if err != nil {
		t.Fatalf("IndexCtx: %v", err)
	}

	assertIndexMetadata(t, store, result.RepoPrefix)
	assertMCPStatus(t, store, result.RepoPrefix)
	assertOptimizedQueries(t, store)
}

func assertIndexMetadata(t *testing.T, store *graph_sqlite.Store, repo string) {
	t.Helper()
	mtimes, err := store.FileMtimes(repo)
	if err != nil {
		t.Fatalf("FileMtimes: %v", err)
	}
	if mtimes["main.go"] <= 0 {
		t.Fatalf("main.go mtime = %d, want positive", mtimes["main.go"])
	}
	state, ok, err := store.GetRepoIndexState(repo)
	if err != nil || !ok {
		t.Fatalf("GetRepoIndexState = %+v, %v, %v; want persisted state", state, ok, err)
	}
	if state.IndexedAt <= 0 || state.NodeCount <= 0 || state.EdgeCount <= 0 {
		t.Fatalf("index state = %+v, want timestamp and graph counts", state)
	}
}

func assertMCPStatus(t *testing.T, store *graph_sqlite.Store, repo string) {
	t.Helper()
	service, err := mcp.NewService(store)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	status, err := service.CodeindexStatus()
	if err != nil {
		t.Fatalf("CodeindexStatus: %v", err)
	}
	if !status.Ready || status.RepoIndexes[repo].IndexedAt <= 0 {
		t.Fatalf("status = %+v, want ready persisted repo index", status)
	}
}

func assertOptimizedQueries(t *testing.T, store *graph_sqlite.Store) {
	t.Helper()
	alpha := singleNodeByName(t, store, "Alpha")
	beta := singleNodeByName(t, store, "Beta")
	spy := &sqliteCapabilitySpy{Reader: store, store: store}
	service, err := mcp.NewService(spy)
	if err != nil {
		t.Fatalf("NewService spy: %v", err)
	}
	summary, err := service.GetFileSummary(mcp.FileSummaryRequest{FilePath: alpha.FilePath})
	if err != nil || len(summary.Symbols) < 3 || spy.fileSubgraphs != 1 {
		t.Fatalf("file summary symbols=%d calls=%d err=%v, want SQLite subgraph path", len(summary.Symbols), spy.fileSubgraphs, err)
	}
	paths, err := service.TraceCallPath(mcp.CallPathRequest{Source: "main", Target: beta.ID, MaxDepth: 3})
	if err != nil || len(paths.Paths) != 1 || spy.reachability != 1 {
		t.Fatalf("call paths=%+v reachability=%d err=%v, want optimized path", paths, spy.reachability, err)
	}
	hotspots, err := service.RiskHotspots(mcp.RiskHotspotsRequest{Limit: 10})
	if err != nil || len(hotspots.Hotspots) == 0 || spy.nodeFanQueries != 1 {
		t.Fatalf("hotspots=%+v fan queries=%d err=%v, want aggregator path", hotspots, spy.nodeFanQueries, err)
	}
}

func singleNodeByName(t *testing.T, store graph_store.Reader, name string) *basetypes.Node {
	t.Helper()
	nodes := store.FindNodesByName(name)
	if len(nodes) != 1 {
		t.Fatalf("FindNodesByName(%q) = %d nodes, want 1", name, len(nodes))
	}
	return nodes[0]
}

func writeIntegrationFile(t *testing.T, root, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}
