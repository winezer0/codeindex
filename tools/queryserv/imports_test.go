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
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/codeindex/tools/queryprojection"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestImportCatalogBackendParity checks complete file pages, raw facts and possible target filters.
func TestImportCatalogBackendParity(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			service, bindings := newImportCatalogFixture(t, backend)
			all, err := service.QueryImportBindings(t.Context(), toolscontract.ImportBindingQuery{})
			want := make([]toolscontract.ImportBinding, 0, len(bindings))
			for _, binding := range bindings {
				want = append(want, queryprojection.ImportBindingFromStored(binding))
			}
			if err != nil || all.SnapshotIdentity == "" || !reflect.DeepEqual(all.Bindings, want) {
				t.Fatalf("bindings=%+v want=%+v error=%v", all, want, err)
			}
			for _, scoped := range []bool{false, true} {
				request := toolscontract.ImportBindingQuery{Limit: 1, ExpectedSnapshotIdentity: all.SnapshotIdentity}
				first := bindings[0]
				if scoped {
					request.WorkspaceID, request.RepoPrefix, request.ProjectID, request.ScopeID = first.WorkspaceID, first.RepoPrefix, first.ProjectID, first.ScopeID
				}
				page, err := service.QueryImportBindingPage(t.Context(), request)
				if err != nil || page.TotalFiles != 2 || page.TotalBindings != 3 || len(page.Files) != 1 || page.Files[0].FilePath != "a.go" || page.Files[0].BindingCount != 2 {
					t.Fatalf("scope=%v page=%+v error=%v", scoped, page, err)
				}
				page.Files[0].Units[0].Bindings[0].CandidateUnitIDs[0] = "changed"
				request.Offset = 1
				page, err = service.QueryImportBindingPage(t.Context(), request)
				if err != nil || len(page.Files) != 1 || page.Files[0].FilePath != "b.go" || page.TotalBindings != 3 {
					t.Fatalf("second page=%+v error=%v", page, err)
				}
				request.Offset, request.UnitID = 0, "possible-a"
				page, err = service.QueryImportBindingPage(t.Context(), request)
				if err != nil || page.TotalFiles != 1 || page.TotalBindings != 1 || !reflect.DeepEqual(page.Files[0].Units[0].Bindings, []toolscontract.ImportBinding{want[0]}) {
					t.Fatalf("possible unit page=%+v error=%v", page, err)
				}
				request.UnitID, request.ImportPath = "", "not-found"
				page, err = service.QueryImportBindingPage(t.Context(), request)
				if err != nil || page.TotalFiles != 0 || !reflect.DeepEqual(page.Files, []toolscontract.ImportBindingFileGroup{}) {
					t.Fatalf("empty page=%+v error=%v", page, err)
				}
			}
			for _, request := range []toolscontract.ImportBindingQuery{{FilePath: "a.go"}, {FilePath: "a.go", WorkspaceID: bindings[0].WorkspaceID, RepoPrefix: bindings[0].RepoPrefix, ProjectID: bindings[0].ProjectID, ScopeID: bindings[0].ScopeID}} {
				got, err := service.QueryImportBindings(t.Context(), request)
				if err != nil || !reflect.DeepEqual(got.Bindings, want[:2]) {
					t.Fatalf("file imports=%+v error=%v", got, err)
				}
			}
		})
	}
}

// newImportCatalogFixture creates identical persisted facts on each backend without source fixtures.
func newImportCatalogFixture(t *testing.T, backend string) (*Service, []graph_store.ImportBinding) {
	t.Helper()
	var store interface {
		graph_store.ContextReader
		graph_store.ScopedImportBindingWriter
		AddNodeContext(context.Context, *basetypes.Node) error
	}
	if backend == "memory" {
		store = graph_memory.New()
	} else {
		db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "imports.sqlite"))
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
	nodes := []*basetypes.Node{{Name: "a.go", FilePath: "a.go", Language: basetypes.LanguageGo, Kind: basetypes.KindFile}, {Name: "b.go", FilePath: "b.go", Language: basetypes.LanguageGo, Kind: basetypes.KindFile}}
	applyQuerySQLiteScope(t, nodes, nil)
	for _, node := range nodes {
		if err := store.AddNodeContext(t.Context(), node); err != nil {
			t.Fatal(err)
		}
	}
	bindings := make([]graph_store.ImportBinding, 0, 3)
	for i, file := range []string{"a.go", "a.go", "b.go"} {
		first := nodes[0]
		binding := graph_store.ImportBinding{WorkspaceID: first.WorkspaceID, RepoPrefix: first.RepoPrefix, ProjectID: first.ProjectID, ScopeID: first.ScopeID, FilePath: file, Language: basetypes.LanguageGo,
			ImportSiteID: basetypes.BuildImportSiteID(basetypes.ImportBindingSourceParserHeuristic, file, i+1, 1), RawImportPath: "example/package", ImportPath: "example/package", LocalName: "package", ImportedName: "Member", ExportedName: "Member", DeclaredPackageName: "package",
			UnitHint: basetypes.CodeUnitHint{UnitKind: basetypes.CodeUnitKindPackage, ModuleID: "module", LogicalPath: "example/package", DisplayName: "package"}, CandidateUnitIDs: []string{"possible-a", "possible-b"}, StartLine: i + 1, StartCol: 1, BindingOrdinal: i,
			BindingKind: basetypes.ImportBindingKindPackage, ResolutionSource: basetypes.ImportBindingSourceParserHeuristic, Origin: basetypes.OriginASTInferred, ModuleClass: basetypes.ModuleDependency, ResolutionState: basetypes.ResolutionAmbiguous}
		if i > 0 {
			binding.TargetUnitID, binding.CandidateUnitIDs, binding.ResolutionState = "exact", []string{"exact"}, basetypes.ResolutionResolved
		}
		bindings = append(bindings, binding)
	}
	if err := store.UpsertImportBindingsInScopeContext(t.Context(), bindings); err != nil {
		t.Fatal(err)
	}
	service, err := NewSnapshotService(t.Context(), SnapshotConfig{Reader: store})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := service.CloseSourceOperations(); err != nil {
			t.Error(err)
		}
	})
	return service, bindings
}

// TestImportCatalogFailures distinguishes failed operations from successful empty pages.
func TestImportCatalogFailures(t *testing.T) {
	service, _ := newImportCatalogFixture(t, "memory")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, test := range []struct {
		name    string
		ctx     context.Context
		request toolscontract.ImportBindingQuery
		want    error
	}{
		{"canceled", ctx, toolscontract.ImportBindingQuery{Limit: 1}, context.Canceled},
		{"stale", t.Context(), toolscontract.ImportBindingQuery{Limit: 1, ExpectedSnapshotIdentity: "stale"}, toolscontract.ErrRevisionMismatch},
		{"zero limit", t.Context(), toolscontract.ImportBindingQuery{}, toolscontract.ErrInvalidCatalogQuery},
		{"too large", t.Context(), toolscontract.ImportBindingQuery{Limit: toolscontract.MaxImportFilePageLimit + 1}, toolscontract.ErrInvalidCatalogQuery},
		{"negative offset", t.Context(), toolscontract.ImportBindingQuery{Limit: 1, Offset: -1}, toolscontract.ErrInvalidCatalogQuery},
		{"file on page", t.Context(), toolscontract.ImportBindingQuery{Limit: 1, FilePath: "a.go"}, toolscontract.ErrInvalidCatalogQuery},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.QueryImportBindingPage(test.ctx, test.request)
			if !errors.Is(err, test.want) {
				t.Fatalf("error=%v want=%v", err, test.want)
			}
		})
	}
	service.persistedStore = unsupportedCatalogReader{service.persistedStore}
	_, listErr := service.QueryImportBindings(t.Context(), toolscontract.ImportBindingQuery{})
	_, pageErr := service.QueryImportBindingPage(t.Context(), toolscontract.ImportBindingQuery{Limit: 1})
	_, scopedErr := service.QueryImportBindingPage(t.Context(), toolscontract.ImportBindingQuery{Limit: 1, ScopeID: "scope"})
	for _, err := range []error{listErr, pageErr, scopedErr} {
		if !errors.Is(err, toolscontract.ErrCapabilityUnavailable) {
			t.Fatalf("unsupported error=%v", err)
		}
	}
}

type importFaultReader struct {
	*graph_memory.Graph
	failure error
}

// ListImportBindingsInScopeContext injects a backend failure without returning a successful empty list.
func (r importFaultReader) ListImportBindingsInScopeContext(context.Context, scope.CodeScope, string) ([]graph_store.ImportBinding, error) {
	return nil, r.failure
}

// ListAllImportBindingsInScopeContext preserves a scope snapshot read failure.
func (r importFaultReader) ListAllImportBindingsInScopeContext(context.Context, scope.CodeScope) ([]graph_store.ImportBinding, error) {
	return nil, r.failure
}

// ListProjectScopesContext preserves scope enumeration failures before cross-scope reads.
func (r importFaultReader) ListProjectScopesContext(context.Context) ([]graph_store.ProjectScope, error) {
	return nil, r.failure
}

// ListImportBindingsPageInScopeContext preserves a scoped page read failure.
func (r importFaultReader) ListImportBindingsPageInScopeContext(context.Context, scope.CodeScope, graph_store.ImportBindingPageQuery) (graph_store.ImportBindingPage, error) {
	return graph_store.ImportBindingPage{}, r.failure
}

// TestImportCatalogReaderFailures propagates read failures through both public operations.
func TestImportCatalogReaderFailures(t *testing.T) {
	failure := errors.New("import backend failed")
	reader := importFaultReader{Graph: graph_memory.New(), failure: failure}
	service, err := NewService(reader)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := service.CloseSourceOperations(); err != nil {
			t.Error(err)
		}
	})
	for _, query := range []toolscontract.ImportBindingQuery{{}, {ScopeID: "s"}, {ScopeID: "s", FilePath: "a.go"}} {
		_, err := service.QueryImportBindings(t.Context(), query)
		if !errors.Is(err, failure) {
			t.Fatalf("query=%+v error=%v", query, err)
		}
		query.FilePath, query.Limit = "", 1
		_, err = service.QueryImportBindingPage(t.Context(), query)
		if !errors.Is(err, failure) {
			t.Fatalf("page=%+v error=%v", query, err)
		}
	}
}
