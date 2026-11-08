package queryserv

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/projectquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestProjectCatalogBackendParity checks exact persisted summaries, overlay isolation and filters.
func TestProjectCatalogBackendParity(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var store interface {
				graph_store.ContextReader
				AddNodeContext(context.Context, *basetypes.Node) error
			}
			if backend == "memory" {
				store = graph_memory.New()
			} else {
				db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "projects.sqlite"))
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
				{Name: "file", Kind: basetypes.KindFile, Language: "go", FilePath: "file.go"},
				{Name: "run", Kind: basetypes.KindFunction, Language: "go", FilePath: "file.go"},
			}
			applyQuerySQLiteScope(t, nodes, nil)
			for _, node := range nodes {
				if err := store.AddNodeContext(t.Context(), node); err != nil {
					t.Fatal(err)
				}
			}
			revision, err := graph_store.CurrentAnalysisRevision(t.Context(), store)
			if err != nil {
				t.Fatal(err)
			}
			overlay := *nodes[1]
			overlay.Name, overlay.ID = "enriched", ""
			overlay.InitNodeID()
			service, err := NewSnapshotService(t.Context(), SnapshotConfig{Reader: store, Facts: &graphquery.EnrichedFactSet{Revision: revision.CacheKey(), Nodes: []*basetypes.Node{&overlay}}})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := service.CloseSourceOperations(); err != nil {
					t.Error(err)
				}
			})
			identity, err := service.SnapshotIdentity(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			first := nodes[0]
			want := toolscontract.ProjectCatalogResult{SnapshotIdentity: identity, Projects: []toolscontract.IndexedProject{{WorkspaceID: first.WorkspaceID, RepoPrefix: first.RepoPrefix, ProjectID: first.ProjectID, ScopeID: first.ScopeID, NodeCount: 2, FileCount: 1, Languages: []string{"go"}}}}
			request := toolscontract.ProjectCatalogRequest{ExpectedSnapshotIdentity: identity}
			got, err := service.QueryProjects(t.Context(), request)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("projects=%+v want=%+v error=%v", got, want, err)
			}
			got.Projects[0].Languages[0] = "changed"
			request.Scope = toolscontract.ScopeFilter{WorkspaceID: first.WorkspaceID, RepoPrefix: first.RepoPrefix, ProjectID: first.ProjectID, ScopeID: first.ScopeID, Language: "go"}
			got, err = service.QueryProjects(t.Context(), request)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("filtered projects=%+v error=%v", got, err)
			}
			for _, filter := range []toolscontract.ScopeFilter{{WorkspaceID: "other"}, {RepoPrefix: "other"}, {ProjectID: "other"}, {ScopeID: "other"}, {Language: "java"}} {
				request.Scope = filter
				got, err = service.QueryProjects(t.Context(), request)
				if err != nil || !reflect.DeepEqual(got.Projects, []toolscontract.IndexedProject{}) {
					t.Fatalf("filter=%+v result=%+v error=%v", filter, got, err)
				}
			}
		})
	}
}

type invalidProjectReader struct{ *graph_memory.Graph }

// ListProjectScopesContext exposes a corrupt persisted scope to verify error propagation.
func (r invalidProjectReader) ListProjectScopesContext(context.Context) ([]graph_store.ProjectScope, error) {
	return []graph_store.ProjectScope{{ProjectID: "incomplete"}}, nil
}

// TestProjectCatalogFailures preserves cancellation, stale snapshots and unavailable capabilities.
func TestProjectCatalogFailures(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, test := range []struct {
		name    string
		ctx     context.Context
		reader  graph_store.ContextReader
		request toolscontract.ProjectCatalogRequest
		want    error
	}{
		{name: "canceled", ctx: ctx, reader: graph_memory.New(), want: context.Canceled},
		{name: "stale", ctx: t.Context(), reader: graph_memory.New(), request: toolscontract.ProjectCatalogRequest{ExpectedSnapshotIdentity: "stale"}, want: toolscontract.ErrRevisionMismatch},
		{name: "unavailable", ctx: t.Context(), reader: unsupportedCatalogReader{graph_memory.New()}, want: toolscontract.ErrCapabilityUnavailable},
		{name: "invalid scope", ctx: t.Context(), reader: invalidProjectReader{graph_memory.New()}, want: projectquery.ErrInvalidScope},
		{name: "package filter", ctx: t.Context(), reader: graph_memory.New(), request: toolscontract.ProjectCatalogRequest{Scope: toolscontract.ScopeFilter{Package: "pkg"}}, want: toolscontract.ErrInvalidCatalogQuery},
	} {
		t.Run(test.name, func(t *testing.T) {
			service, err := NewService(test.reader)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := service.CloseSourceOperations(); err != nil {
					t.Error(err)
				}
			})
			_, err = service.QueryProjects(test.ctx, test.request)
			if !errors.Is(err, test.want) {
				t.Fatalf("error=%v want=%v", err, test.want)
			}
		})
	}
}
