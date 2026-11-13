package queryserv_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/codeindex/tools/queryserv"
	contract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
)

type sqliteCapabilitySpy struct {
	graph_store.ContextReader
	store          *graph_sqlite.Store
	fileSubgraphs  int
	nodeFanQueries int
}

func (s *sqliteCapabilitySpy) ListImportBindingsInScopeContext(ctx context.Context, codeScope scope.CodeScope, filePath string) ([]graph_store.ImportBinding, error) {
	return s.store.ListImportBindingsInScopeContext(ctx, codeScope, filePath)
}

func (s *sqliteCapabilitySpy) FindImportBindingInScopeContext(ctx context.Context, codeScope scope.CodeScope, filePath, localName string) (graph_store.ImportBinding, bool, error) {
	return s.store.FindImportBindingInScopeContext(ctx, codeScope, filePath, localName)
}

func (s *sqliteCapabilitySpy) GetNodeContext(ctx context.Context, id string) (*basetypes.Node, error) {
	return s.store.GetNodeContext(ctx, id)
}
func (s *sqliteCapabilitySpy) GetNodesByIDsContext(ctx context.Context, ids []string) (map[string]*basetypes.Node, error) {
	return s.store.GetNodesByIDsContext(ctx, ids)
}
func (s *sqliteCapabilitySpy) GetOutEdgesContext(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	return s.store.GetOutEdgesContext(ctx, id)
}
func (s *sqliteCapabilitySpy) GetInEdgesContext(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	return s.store.GetInEdgesContext(ctx, id)
}
func (s *sqliteCapabilitySpy) GetOutEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	return s.store.GetOutEdgesByNodeIDsContext(ctx, ids)
}
func (s *sqliteCapabilitySpy) GetInEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	return s.store.GetInEdgesByNodeIDsContext(ctx, ids)
}
func (s *sqliteCapabilitySpy) AllNodesContext(ctx context.Context) ([]*basetypes.Node, error) {
	return s.store.AllNodesContext(ctx)
}
func (s *sqliteCapabilitySpy) AllEdgesContext(ctx context.Context) ([]*basetypes.Edge, error) {
	return s.store.AllEdgesContext(ctx)
}
func (s *sqliteCapabilitySpy) StatsContext(ctx context.Context) (graph_store.GraphStats, error) {
	return s.store.StatsContext(ctx)
}
func (s *sqliteCapabilitySpy) RepoStatsContext(ctx context.Context) (map[string]graph_store.GraphStats, error) {
	return s.store.RepoStatsContext(ctx)
}
func (s *sqliteCapabilitySpy) GetFileSubGraphContext(ctx context.Context, path string) ([]*basetypes.Node, []*basetypes.Edge, error) {
	s.fileSubgraphs++
	return s.store.GetFileSubGraphContext(ctx, path)
}
func (s *sqliteCapabilitySpy) NodeFanCountsContext(ctx context.Context, ids []string, inKinds, outKinds []basetypes.EdgeKind) ([]graph_store.NodeFanRow, error) {
	s.nodeFanQueries++
	return s.store.NodeFanCountsContext(ctx, ids, inKinds, outKinds)
}
func TestSQLiteIndexToMCPQueryCapabilities(t *testing.T) {
	root := t.TempDir()
	writeIntegrationFile(t, root, "go.mod", "module example.com/integration\ngo 1.21\n")
	writeIntegrationFile(t, root, "main.go", `package main
func main() { Alpha() }
func Alpha() { Beta() }
func Beta() {}
func Forward(input string) { copied := input; Sink(copied) }
func Sink(value string) {}
`)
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
	cfg.EnableSemanticPhase = false
	idx, err := indexer.New(store, registry, cfg, nil)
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
	assertIndexedDataflowPath(t, store)
}
func TestSQLiteDynamicCandidatesRemainOptIn(t *testing.T) {
	root := t.TempDir()
	writeIntegrationFile(t, root, "go.mod", "module example.com/dynamic\ngo 1.21\n")
	writeIntegrationFile(t, root, "main.go", `package main
import "reflect"
type Runner struct{}
func (Runner) Run() {}
func dispatch(value reflect.Value) { value.MethodByName("Run").Call() }
func main() { dispatch(reflect.ValueOf(Runner{})) }
`)
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "dynamic.sqlite"))
	if err != nil {
		t.Fatalf("Open SQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	registry := tsmgr.NewRegistry()
	registry.RegisterAll()
	cfg := indexer.DefaultConfig()
	cfg.RepoPrefix = "dynamic"
	cfg.WorkspaceID = "dynamic-workspace"
	cfg.MaxWorkers = 1
	cfg.CrashIsolation = false
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.EnableSemanticPhase = false
	idx, err := indexer.New(store, registry, cfg, nil)
	if err != nil {
		t.Fatalf("New indexer: %v", err)
	}
	if _, err := idx.IndexCtx(t.Context(), root); err != nil {
		t.Fatalf("IndexCtx: %v", err)
	}
	service, err := queryserv.NewService(store)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	without, err := service.FindCallees(t.Context(), contract.CallQueryRequest{Symbol: "dispatch", Depth: 1, Limit: 10})
	if err != nil {
		t.Fatalf("FindCallees default: %v", err)
	}
	if len(without.Nodes) != 1 || without.Nodes[0].Name != "MethodByName" || !hasDynamicBoundary(without.Boundaries) {
		t.Fatalf("default dynamic result = %+v, want the actual receiver factory and a dynamic boundary", without)
	}
	with, err := service.FindCallees(t.Context(), contract.CallQueryRequest{Symbol: "dispatch", Depth: 1, Limit: 10, IncludeDynamicCandidates: true})
	if err != nil {
		t.Fatalf("FindCallees explicit: %v", err)
	}
	if len(with.Nodes) != 2 || len(with.Edges) != 2 || !slices.ContainsFunc(with.Nodes, func(node contract.NodeInfo) bool { return node.Name == "Run" }) || !slices.ContainsFunc(with.Nodes, func(node contract.NodeInfo) bool { return node.Name == "MethodByName" }) {
		t.Fatalf("explicit dynamic result = %+v, want the actual factory and one projected candidate", with)
	}
}
func hasDynamicBoundary(boundaries []contract.PotentialSinkInfo) bool {
	for _, boundary := range boundaries {
		if boundary.Edge.DynamicMechanism == string(basetypes.DynamicMechanismReflection) {
			return true
		}
	}
	return false
}
func assertIndexedDataflowPath(t *testing.T, store *graph_sqlite.Store) {
	t.Helper()
	source := singleNodeByName(t, store, "input")
	local := singleNodeByName(t, store, "copied")
	target := singleNodeByName(t, store, "value")
	service, err := queryserv.NewService(store)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	result, err := service.QueryFlowPaths(context.Background(), contract.FlowPathRequest{
		SourceIDs: []string{source.ID},
		TargetIDs: []string{target.ID},
		FlowQueryOptions: contract.FlowQueryOptions{Profile: basetypes.FlowData,
			MaxDepth:   4,
			Limit:      4,
			ScanBudget: 100,
		},
	})
	if err != nil {
		t.Fatalf("QueryFlowPaths: %v", err)
	}
	if result.Truncated || result.ScannedNodes < 3 || result.ScannedEdges < 2 || len(result.Paths) != 1 {
		t.Fatalf("dataflow result = %+v, want one complete indexed path", result)
	}
	path := result.Paths[0]
	assertStrings(t, path.NodeIDs, []string{source.ID, local.ID, target.ID})
	if path.Confidence <= 0 || len(path.Edges) != 2 {
		t.Fatalf("path = %+v, want positive confidence and two evidence edges", path)
	}
	assertDataflowStep(t, path.Edges[0], source.ID, local.ID, basetypes.EdgeValueFlow)
	assertDataflowStep(t, path.Edges[1], local.ID, target.ID, basetypes.EdgeArgOf)
}
func assertDataflowStep(t *testing.T, step contract.EdgeInfo, from, to string, kind basetypes.EdgeKind) {
	t.Helper()
	if step.From != from || step.To != to || step.Kind != kind || step.Origin == "" {
		t.Fatalf("step = %+v, want %s --%s--> %s with origin", step, from, kind, to)
	}
}
func assertStrings(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("values = %v, want %v", got, want)
	}
}
func assertIndexMetadata(t *testing.T, store *graph_sqlite.Store, repo string) {
	t.Helper()
	scopes, err := store.ListScopesContext(context.Background(), scope.ScopeFilter{RepoPrefix: repo, ProjectID: "."})
	if err != nil || len(scopes) != 1 {
		t.Fatalf("root scopes = %+v, %v; want one scope", scopes, err)
	}
	scopeID := scopes[0].ScopeID
	mtimes, err := store.FileMtimesContext(context.Background(), scopeID)
	if err != nil {
		t.Fatalf("FileMtimes: %v", err)
	}
	if mtimes["main.go"] <= 0 {
		t.Fatalf("main.go mtime = %d, want positive", mtimes["main.go"])
	}
	state, ok, err := store.GetRepoIndexStateContext(context.Background(), scopeID)
	if err != nil || !ok {
		t.Fatalf("GetRepoIndexState = %+v, %v, %v; want persisted state", state, ok, err)
	}
	if state.IndexedAt <= 0 || state.NodeCount <= 0 || state.EdgeCount <= 0 {
		t.Fatalf("index state = %+v, want timestamp and graph counts", state)
	}
	if indexer.ContextContractStale(state.AnalysisContractSnapshot) {
		t.Fatalf("index state context contract = %q, want current", state.AnalysisContractSnapshot)
	}
}
func assertMCPStatus(t *testing.T, store *graph_sqlite.Store, repo string) {
	t.Helper()
	service, err := queryserv.NewService(store)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	status, err := service.CodeindexStatus(context.Background())
	if err != nil {
		t.Fatalf("CodeindexStatus: %v", err)
	}
	if !status.Ready || len(status.RepoIndexes) != 1 {
		t.Fatalf("status = %+v, want ready persisted repo index", status)
	}
	for _, index := range status.RepoIndexes {
		if index.RepoPrefix != repo || index.IndexedAt <= 0 {
			t.Fatalf("status = %+v, want readable scope index", status)
		}
	}
	if !status.Capabilities["symbol_search"] || status.Capabilities["symbol_bundle_search"] {
		t.Fatalf("capabilities = %v, SQLite must expose FTS symbol search without bundles", status.Capabilities)
	}
}
func assertOptimizedQueries(t *testing.T, store *graph_sqlite.Store) {
	t.Helper()
	alpha := singleNodeByName(t, store, "Alpha")
	beta := singleNodeByName(t, store, "Beta")
	main := singleNodeByName(t, store, "main")
	spy := &sqliteCapabilitySpy{ContextReader: store, store: store}
	service, err := queryserv.NewService(spy)
	if err != nil {
		t.Fatalf("NewService spy: %v", err)
	}
	summary, err := service.GetFileSummary(context.Background(), contract.FileSummaryRequest{FilePath: alpha.FilePath})
	if err != nil || len(summary.Symbols) < 3 || spy.fileSubgraphs != 1 {
		t.Fatalf("file summary symbols=%d calls=%d err=%v, want SQLite subgraph path", len(summary.Symbols), spy.fileSubgraphs, err)
	}
	paths, err := service.QueryFlowPaths(context.Background(), contract.FlowPathRequest{
		SourceIDs: []string{main.ID},
		TargetIDs: []string{beta.ID},
		FlowQueryOptions: contract.FlowQueryOptions{Profile: basetypes.FlowCall,
			MaxDepth: 3,
		},
	})
	if err != nil || len(paths.Paths) != 1 || paths.ScannedNodes != 3 || paths.ScannedEdges != 2 || paths.Truncated || len(paths.Gaps) != 0 {
		t.Fatalf("call paths=%+v err=%v, want complete bounded path without unrelated gaps", paths, err)
	}
	hotspots, err := service.RiskHotspots(context.Background(), contract.RiskHotspotsRequest{Limit: 10})
	if err != nil || len(hotspots.Hotspots) == 0 || spy.nodeFanQueries != 1 {
		t.Fatalf("hotspots=%+v fan queries=%d err=%v, want aggregator path", hotspots, spy.nodeFanQueries, err)
	}
}
func singleNodeByName(t *testing.T, store graph_store.ContextReader, name string) *basetypes.Node {
	t.Helper()
	nodes, _ := store.FindNodesByNameContext(context.Background(), name)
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
