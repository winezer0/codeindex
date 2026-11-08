package queryserv

import (
	"context"
	"errors"
	"maps"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestStatisticsBackendParity checks complete native statistics, filters, budgets, and detached results.
func TestStatisticsBackendParity(t *testing.T) {
	var baseline *toolscontract.GraphStats
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var store interface {
				graph_store.ContextReader
				AddNodeContext(context.Context, *basetypes.Node) error
				AddEdgeContext(context.Context, *basetypes.Edge) error
			}
			if backend == "memory" {
				store = graph_memory.New()
			} else {
				db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "statistics.sqlite"))
				if err != nil {
					t.Fatal(err)
				}
				registerQuerySQLiteContract(t, db)
				t.Cleanup(func() {
					if err := db.Close(); err != nil {
						t.Error(err)
					}
				})
				store = db
			}
			nodes := []*basetypes.Node{
				{Name: "file", Kind: basetypes.KindFile, FilePath: "sample.go", Language: "go", PkgName: "sample"},
				{Name: "caller", Kind: basetypes.KindFunction, FilePath: "sample.go", Language: "go", PkgName: "sample"},
				{Name: "target", Kind: basetypes.KindFunction, FilePath: "sample.go", Language: "go", PkgName: "sample"},
			}
			applyQuerySQLiteScope(t, nodes, nil)
			for _, node := range nodes {
				if err := store.AddNodeContext(t.Context(), node); err != nil {
					t.Fatal(err)
				}
			}
			if err := store.AddEdgeContext(t.Context(), &basetypes.Edge{From: nodes[1].ID, To: nodes[2].ID, Kind: basetypes.EdgeCalls, SourceFile: "sample.go"}); err != nil {
				t.Fatal(err)
			}
			revision, err := graph_store.CurrentAnalysisRevision(t.Context(), store)
			if err != nil {
				t.Fatal(err)
			}
			overlay := *nodes[2]
			overlay.ID, overlay.Name = "overlay", "overlay"
			service, err := NewSnapshotService(t.Context(), SnapshotConfig{Reader: store, Facts: &graphquery.EnrichedFactSet{Revision: revision.CacheKey(), Nodes: []*basetypes.Node{&overlay}}})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := service.CloseSourceOperations(); err != nil {
					t.Error(err)
				}
			})
			got, err := service.QueryStatistics(t.Context(), toolscontract.StatsQuery{})
			if err != nil {
				t.Fatal(err)
			}
			if got.SnapshotIdentity == "" || got.TotalNodes != 3 || got.TotalEdges != 1 || got.FileCount != 1 || !reflect.DeepEqual(got.NodeKinds, map[string]int{string(basetypes.KindFile): 1, string(basetypes.KindFunction): 2}) || !reflect.DeepEqual(got.Languages, map[string]int{"go": 3}) || got.SupplementTruncation.Truncated || !got.PackageStatsExact || !got.EdgeQualityExact || !got.EntrypointCountExact {
				t.Fatalf("statistics=%+v", got)
			}
			identity := got.SnapshotIdentity
			got.SnapshotIdentity = ""
			if baseline == nil {
				copy := got
				copy.NodeKinds = maps.Clone(got.NodeKinds)
				baseline = &copy
			} else if !reflect.DeepEqual(got, *baseline) {
				t.Fatalf("backend differs: got=%+v want=%+v", got, *baseline)
			}
			got.NodeKinds[string(basetypes.KindFile)] = 99
			request := toolscontract.StatsQuery{ExpectedSnapshotIdentity: identity, Packages: []string{"sample", "sample"}, WorkspaceID: nodes[0].WorkspaceID, RepoPrefix: nodes[0].RepoPrefix, ProjectID: nodes[0].ProjectID, ScopeID: nodes[0].ScopeID}
			filtered, err := service.QueryStatistics(t.Context(), request)
			if err != nil || filtered.TotalNodes != 3 || filtered.NodeKinds[string(basetypes.KindFile)] != 1 {
				t.Fatalf("filtered=%+v error=%v", filtered, err)
			}
			request.MaxNodes, request.MaxEdges = 1, 1
			limited, err := service.QueryStatistics(t.Context(), request)
			if err != nil || limited.TotalNodes != 3 || !limited.SupplementTruncation.Truncated || limited.PackageStatsExact {
				t.Fatalf("bounded statistics=%+v error=%v", limited, err)
			}
			request = toolscontract.StatsQuery{WorkspaceID: "other"}
			empty, err := service.QueryStatistics(t.Context(), request)
			if err != nil || empty.TotalNodes != 0 || empty.TotalEdges != 0 || !reflect.DeepEqual(empty.NodeKinds, map[string]int{}) || !reflect.DeepEqual(empty.UnknownNodeKinds, []string{}) {
				t.Fatalf("empty=%+v error=%v", empty, err)
			}
		})
	}
}

// TestStatisticsRejectsInvalidOrUnavailableQueries preserves strict snapshot and read errors.
func TestStatisticsRejectsInvalidOrUnavailableQueries(t *testing.T) {
	service := &Service{store: graph_memory.New(), persistedStore: graph_memory.New()}
	for _, request := range []toolscontract.StatsQuery{{MaxNodes: -1}, {MaxEdges: -1}, {MaxNodes: toolscontract.MaxStatisticsWorkLimit + 1}, {MaxEdges: toolscontract.MaxStatisticsWorkLimit + 1}} {
		if _, err := service.QueryStatistics(t.Context(), request); !errors.Is(err, toolscontract.ErrInvalidCatalogQuery) {
			t.Fatalf("request=%+v error=%v", request, err)
		}
	}
	if _, err := service.QueryStatistics(t.Context(), toolscontract.StatsQuery{ExpectedSnapshotIdentity: "stale"}); !errors.Is(err, toolscontract.ErrRevisionMismatch) {
		t.Fatalf("stale error=%v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := service.QueryStatistics(ctx, toolscontract.StatsQuery{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled error=%v", err)
	}
	service.persistedStore = unsupportedCatalogReader{graph_memory.New()}
	if _, err := service.QueryStatistics(t.Context(), toolscontract.StatsQuery{}); !errors.Is(err, toolscontract.ErrCapabilityUnavailable) {
		t.Fatalf("unavailable error=%v", err)
	}
}

type statisticsFaultReader struct {
	*graph_memory.Graph
	fail string
	err  error
}

// StatsQueryContext preserves aggregate backend failures.
func (r statisticsFaultReader) StatsQueryContext(ctx context.Context, query graph_store.NodeQuery) (graph_store.GraphStats, error) {
	if r.fail == "counts" {
		return graph_store.GraphStats{}, r.err
	}
	return r.Graph.StatsQueryContext(ctx, query)
}

// ListProjectScopesContext supplies two independent persisted scope identities.
func (r statisticsFaultReader) ListProjectScopesContext(context.Context) ([]graph_store.ProjectScope, error) {
	if r.fail == "scopes" {
		return nil, r.err
	}
	return []graph_store.ProjectScope{{WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: "first"}, {WorkspaceID: "other", RepoPrefix: "other", ProjectID: "other", ScopeID: "second"}}, nil
}

// GetRepoIndexStateContext supplies explicit timestamps without requiring write capabilities.
func (r statisticsFaultReader) GetRepoIndexStateContext(_ context.Context, id string) (graph_store.RepoIndexState, bool, error) {
	if r.fail == "index" {
		return graph_store.RepoIndexState{}, false, r.err
	}
	stamp := int64(100)
	if id == "second" {
		stamp = 200
	}
	return graph_store.RepoIndexState{IndexedAt: stamp}, true, nil
}

// TestStatisticsIndexTimeUsesSelectedScopes checks deterministic freshness and propagated backend errors.
func TestStatisticsIndexTimeUsesSelectedScopes(t *testing.T) {
	wantErr := errors.New("statistics backend failed")
	reader := statisticsFaultReader{Graph: graph_memory.New(), err: wantErr}
	service := &Service{store: reader, persistedStore: reader}
	for _, request := range []toolscontract.StatsQuery{{WorkspaceID: "w"}, {RepoPrefix: "r"}, {ProjectID: "p"}, {ScopeID: "first"}} {
		stamp, err := service.statisticsIndexTime(t.Context(), request)
		if err != nil || stamp == nil || stamp.Unix() != 100 {
			t.Fatalf("request=%+v stamp=%v error=%v", request, stamp, err)
		}
	}
	stamp, err := service.statisticsIndexTime(t.Context(), toolscontract.StatsQuery{})
	if err != nil || stamp == nil || stamp.Unix() != 200 {
		t.Fatalf("latest=%v error=%v", stamp, err)
	}
	stamp, err = service.statisticsIndexTime(t.Context(), toolscontract.StatsQuery{ScopeID: "absent"})
	if err != nil || stamp != nil {
		t.Fatalf("absent=%v error=%v", stamp, err)
	}
	for _, stage := range []string{"counts", "scopes", "index"} {
		reader.fail = stage
		service.persistedStore = reader
		if _, err := service.QueryStatistics(t.Context(), toolscontract.StatsQuery{}); !errors.Is(err, wantErr) {
			t.Fatalf("stage=%s error=%v", stage, err)
		}
	}
}
