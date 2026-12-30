package graphhttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/scope"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestWorkspaceSharedQueryOwnerProduction covers production publication, replacement and shutdown.
// This core ownership regression remains enabled in short mode despite indexing a small fixture.
func TestWorkspaceSharedQueryOwnerProduction(t *testing.T) {
	root := t.TempDir()
	fixture, err := testfixture.Path("others/flow-closure")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"main.go", "go.mod"} {
		data, err := os.ReadFile(filepath.Join(fixture, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	state := newTestWorkspaceState(t)
	t.Cleanup(func() {
		if err := state.CloseProject(); err != nil {
			t.Error(err)
		}
	})
	if err := state.OpenProject(t.Context(), workspace.OpenOptions{Root: root, Action: workspace.IndexActionAuto}, nil); err != nil {
		t.Fatal(err)
	}
	first := testConnection(state).Index
	if first == nil || first.Queries == nil {
		t.Fatal("workspace did not retain its prepared query owner")
	}
	if first.Preparation == nil || first.Preparation.Incomplete() {
		t.Fatalf("fresh build diagnostics lost: %+v", first.Preparation)
	}
	var want toolscontract.ProjectCatalogResult
	if err := first.Queries.WithService(t.Context(), func(service *codequery.Service) error {
		var err error
		want, err = service.QueryProjects(t.Context(), toolscontract.ProjectCatalogRequest{})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	server := &handler{state: state}
	response := httptest.NewRecorder()
	server.serveProjectHTTP(response, httptest.NewRequest(http.MethodGet, "/api/codegraph/codeindex/projects", nil))
	var got []toolscontract.IndexedProject
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || !reflect.DeepEqual(got, want.Projects) {
		t.Fatalf("HTTP projects=%s want=%+v", response.Body.String(), want)
	}
	var imports toolscontract.ImportBindingResult
	var importPage toolscontract.ImportBindingPage
	if err := first.Queries.WithService(t.Context(), func(service *codequery.Service) error {
		var err error
		imports, err = service.QueryImportBindings(t.Context(), toolscontract.ImportBindingQuery{FilePath: "main.go"})
		if err != nil {
			return err
		}
		importPage, err = service.QueryImportBindingPage(t.Context(), toolscontract.ImportBindingQuery{Limit: toolscontract.MaxImportFilePageLimit})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	response = httptest.NewRecorder()
	server.importBindings(response, httptest.NewRequest(http.MethodGet, "/api/codegraph/imports?file=main.go", nil))
	var returnedBindings []toolscontract.ImportBinding
	if err := json.Unmarshal(response.Body.Bytes(), &returnedBindings); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || !reflect.DeepEqual(returnedBindings, imports.Bindings) {
		t.Fatalf("HTTP imports=%s want=%+v", response.Body.String(), imports)
	}
	response = httptest.NewRecorder()
	server.importBindingInfo(response, httptest.NewRequest(http.MethodGet, "/api/codegraph/imports/all?page_size=500", nil))
	var returnedPage importBindingListResponse
	if err := json.Unmarshal(response.Body.Bytes(), &returnedPage); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || !reflect.DeepEqual(returnedPage.Files, importPage.Files) || returnedPage.TotalBindings != importPage.TotalBindings || returnedPage.TotalFiles != importPage.TotalFiles {
		t.Fatalf("HTTP import page=%s want=%+v", response.Body.String(), importPage)
	}
	assertWorkspaceCatalogHTTP(t, server, first.Queries, root)
	if err := state.OpenProject(t.Context(), workspace.OpenOptions{Root: root, Action: workspace.IndexActionLoad}, nil); err != nil {
		t.Fatal(err)
	}
	httpfixture.AssertClosedQueryOwner(t, first.Queries)
	second := testConnection(state).Index
	if err := state.CloseProject(); err != nil {
		t.Fatal(err)
	}
	httpfixture.AssertClosedQueryOwner(t, second.Queries)
	if testConnection(state).Index != nil {
		t.Fatal("closed workspace retained an owner")
	}
}

// assertWorkspaceCatalogHTTP checks native statistics and file evidence through the production owner.
func assertWorkspaceCatalogHTTP(t *testing.T, server *handler, owner *codequery.Session, root string) {
	t.Helper()
	var wantStats toolscontract.GraphStats
	var wantFiles []FileSummary
	if err := owner.WithService(t.Context(), func(service *codequery.Service) error {
		var err error
		wantStats, err = service.QueryStatistics(t.Context(), toolscontract.StatsQuery{})
		if err != nil {
			return err
		}
		page, err := service.QueryNodes(t.Context(), toolscontract.NodeCatalogRequest{
			CatalogPage: toolscontract.CatalogPage{Limit: toolscontract.MaxCatalogLimit, ExpectedSnapshotIdentity: wantStats.SnapshotIdentity},
		})
		if err != nil {
			return err
		}
		if page.Truncated {
			t.Fatal("small production fixture exceeded one native catalog page")
		}
		fileNodes := make([]toolscontract.NodeInfo, 0)
		for _, node := range page.Nodes {
			if node.Kind == basetypes.KindFile {
				fileNodes = append(fileNodes, node)
			}
		}
		wantFiles = summarizeFiles(root, fileNodes, page.Nodes)
		sortFiles(wantFiles, "", "")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	server.stats(response, httptest.NewRequest(http.MethodGet, "/api/codegraph/stats", nil))
	var stats toolscontract.GraphStats
	if err := json.Unmarshal(response.Body.Bytes(), &stats); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || !reflect.DeepEqual(stats, wantStats) {
		t.Fatalf("HTTP stats=%s native=%+v", response.Body.String(), wantStats)
	}
	response = httptest.NewRecorder()
	server.fileList(response, httptest.NewRequest(http.MethodGet, "/api/codegraph/files?page=1&pageSize=500", nil))
	var files fileListResponse
	if err := json.Unmarshal(response.Body.Bytes(), &files); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || files.SnapshotIdentity != wantStats.SnapshotIdentity || files.Truncated ||
		files.Total != len(wantFiles) || files.TotalPages != 1 || !reflect.DeepEqual(files.Files, wantFiles) {
		t.Fatalf("HTTP files=%s native=%+v", response.Body.String(), wantFiles)
	}
}

type webImportPageReader struct {
	*graph_memory.Graph
	scope scope.CodeScope
	query graph_store.ImportBindingPageQuery
}

type webImportFileReader struct {
	*graph_memory.Graph
	scope scope.CodeScope
	file  string
}

// ListImportBindingsInScopeContext records scoped file reads through the public import operation.
func (r *webImportFileReader) ListImportBindingsInScopeContext(_ context.Context, codeScope scope.CodeScope, file string) ([]graph_store.ImportBinding, error) {
	r.scope, r.file = codeScope, file
	return []graph_store.ImportBinding{{WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID, FilePath: file, ImportPath: "os/exec"}}, nil
}

// ListImportBindingsPageInScopeContext records HTTP-to-public-to-storage request propagation.
func (r *webImportPageReader) ListImportBindingsPageInScopeContext(_ context.Context, codeScope scope.CodeScope, query graph_store.ImportBindingPageQuery) (graph_store.ImportBindingPage, error) {
	r.scope, r.query = codeScope, query
	return graph_store.ImportBindingPage{Items: []graph_store.ImportBinding{{FilePath: "main.go", ImportPath: "os/exec"}}, TotalFiles: 1, TotalBindings: 1}, nil
}

// webCatalogHandler composes test HTTP routes with the same public owner used in production.
func webCatalogHandler(t *testing.T, reader graph_store.ContextReader) http.Handler {
	t.Helper()
	return webQueryHandler(t, httpfixture.WebCatalogSource{Reader: reader})
}

// webFileCatalog composes the isolated file-list fixture through native graph contracts.
func webFileCatalog(t *testing.T) http.Handler {
	t.Helper()
	graph := graph_memory.New()
	for _, node := range httpfixture.TestFileNodes {
		if err := graph.AddNodeContext(t.Context(), &basetypes.Node{ID: node.ID, Name: node.Name, Kind: basetypes.KindFile,
			FilePath: node.FilePath, Language: node.Language}); err != nil {
			t.Fatal(err)
		}
	}
	return webCatalogHandler(t, graph)
}
