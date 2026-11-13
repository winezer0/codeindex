package workspace

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

func TestWorkspaceStateUsesInjectedLogger(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&output, nil))
	state := newTestWorkspaceState(t, logger)

	if err := state.CloseProject(); err != nil {
		t.Fatalf("close project: %v", err)
	}
	if !strings.Contains(output.String(), "project connection closed") {
		t.Fatalf("injected logger did not receive state log: %q", output.String())
	}
}

func TestWorkspaceStateDoesNotUseProcessDefaultLogger(t *testing.T) {
	var output bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&output, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	if err := newTestWorkspaceState(t).CloseProject(); err != nil {
		t.Fatalf("close project: %v", err)
	}
	if output.Len() != 0 {
		t.Fatalf("workspace state unexpectedly used process default logger: %q", output.String())
	}
}

func TestOpenWithProgressRebuildsLoadedIndex(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping workspace index rebuild integration test in short mode")
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package sample\nfunc Main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	state := newTestWorkspaceState(t)
	if err := state.Open(context.Background(), root, true, false); err != nil {
		t.Fatalf("initial index: %v", err)
	}
	if err := state.Open(context.Background(), root, true, false); err != nil {
		t.Fatalf("reindex loaded project: %v", err)
	}
	if _, provider, _ := testSnapshot(state); provider != nil {
		t.Cleanup(func() { _ = provider.Close(nil) })
	} else {
		t.Fatal("reindex did not publish a provider")
	}
}

func TestAutoBuildIncrementallyUpdatesExistingIndex(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping workspace index rebuild integration test in short mode")
	}
	root := t.TempDir()
	path := filepath.Join(root, "main.go")
	if err := os.WriteFile(path, []byte("package sample\nfunc Main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	state := newTestWorkspaceState(t)
	if err := state.OpenProject(context.Background(), OpenOptions{Root: root, Action: IndexActionRebuild}, nil); err != nil {
		t.Fatalf("initial index: %v", err)
	}
	if err := os.WriteFile(path, []byte("package sample\nfunc MainV2() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := state.OpenProject(context.Background(), OpenOptions{Root: root, Action: IndexActionAuto}, nil); err != nil {
		t.Fatalf("automatic update: %v", err)
	}
	provider := state.prepared
	if provider == nil {
		t.Fatal("automatic update did not publish a provider")
	}
	defer provider.Close(nil)
	nodes, err := workspaceTestNodes(t, state, toolscontract.NodeCatalogRequest{Text: "MainV2", CatalogPage: toolscontract.CatalogPage{Limit: 20}})
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) == 0 {
		t.Fatal("automatic update did not publish changed source")
	}
}

func TestAutoBuildCreatesMissingIndex(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping workspace index build integration test in short mode")
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package sample\nfunc Main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(root, "codeindex.sqlite")
	if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
		t.Fatalf("test fixture unexpectedly has an index: %v", err)
	}

	state := newTestWorkspaceState(t)
	if err := state.OpenProject(context.Background(), OpenOptions{Root: root, Action: IndexActionAuto}, nil); err != nil {
		t.Fatalf("automatic build without an index: %v", err)
	}
	provider := state.prepared
	if provider == nil {
		t.Fatal("automatic build without an index did not publish a provider")
	}
	defer provider.Close(nil)
	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("automatic build did not publish an index: %v", err)
	}
}

func TestAutoBuildAcceptsUnchangedIndex(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping workspace index build integration test in short mode")
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package sample\nfunc Main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	state := newTestWorkspaceState(t)
	if err := state.OpenProject(context.Background(), OpenOptions{Root: root, Action: IndexActionRebuild}, nil); err != nil {
		t.Fatalf("initial index: %v", err)
	}
	if state.prepared == nil {
		t.Fatal("initial index did not publish a provider")
	}
	if err := state.OpenProject(context.Background(), OpenOptions{Root: root, Action: IndexActionAuto}, nil); err != nil {
		t.Fatalf("unchanged automatic update: %v", err)
	}
	if state.prepared == nil {
		t.Fatal("unchanged automatic update did not publish a provider")
	}
	defer state.prepared.Close(nil)
}

func TestAutoBuildRebuildsStaleAnalysisContract(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping workspace index rebuild integration test in short mode")
	}
	root := t.TempDir()
	path := filepath.Join(root, "main.go")
	if err := os.WriteFile(path, []byte("package sample\nfunc Main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	state := newTestWorkspaceState(t)
	if err := state.OpenProject(context.Background(), OpenOptions{Root: root, Action: IndexActionRebuild}, nil); err != nil {
		t.Fatalf("initial index: %v", err)
	}
	if err := state.CloseProject(); err != nil {
		t.Fatalf("close initial provider: %v", err)
	}

	dbPath := filepath.Join(root, "codeindex.sqlite")
	store, err := graph_sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("open generated index: %v", err)
	}
	scopes, err := store.ListScopesContext(context.Background(), scope.ScopeFilter{})
	if err != nil || len(scopes) == 0 {
		store.Close()
		if err == nil {
			err = fmt.Errorf("no persisted project scope")
		}
		t.Fatalf("read generated scope: %v", err)
	}
	codeScope := scopes[0]
	if err := store.SetRepoIndexStateContext(context.Background(), graph_store.RepoIndexState{
		ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID,
		RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID,
		AnalysisContractSnapshot: `{"__codeindex_context_contract":1}`,
	}); err != nil {
		store.Close()
		t.Fatalf("seed stale analysis contract: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close stale index: %v", err)
	}

	if err := os.WriteFile(path, []byte("package sample\nfunc MainV2() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := state.OpenProject(context.Background(), OpenOptions{Root: root, Action: IndexActionAuto}, nil); err != nil {
		t.Fatalf("automatic rebuild of stale index: %v", err)
	}
	provider := state.prepared
	if provider == nil {
		t.Fatal("automatic rebuild did not publish a provider")
	}
	defer provider.Close(nil)
	nodes, err := workspaceTestNodes(t, state, toolscontract.NodeCatalogRequest{Text: "MainV2", CatalogPage: toolscontract.CatalogPage{Limit: 20}})
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) == 0 {
		t.Fatal("automatic rebuild did not publish the rebuilt source")
	}
}

func TestLoadExistingDoesNotCreateMissingIndex(t *testing.T) {
	state := newTestWorkspaceState(t)
	if err := state.OpenProject(context.Background(), OpenOptions{Root: t.TempDir(), Action: IndexActionLoad}, nil); err == nil {
		t.Fatal("load existing accepted a missing index")
	}
}

func TestCloseProjectClearsWorkspaceWithoutRemovingIndex(t *testing.T) {
	state := newTestWorkspaceState(t)
	state.root = `C:\repo`
	state.dbPath = filepath.Join(t.TempDir(), "codeindex.sqlite")
	state.includeTestFiles = true

	if err := state.CloseProject(); err != nil {
		t.Fatalf("closeProject() error = %v", err)
	}
	root, provider, _ := testSnapshot(state)
	if root != "" || provider != nil || state.dbPath != "" || state.IndexIncludesTestFiles() {
		t.Fatalf("workspace after close = root %q provider %v db %q include_tests %v", root, provider, state.dbPath, state.IndexIncludesTestFiles())
	}
}

// workspaceTestNodes reads the published owner through its public catalog contract.
func workspaceTestNodes(t *testing.T, state *State, request toolscontract.NodeCatalogRequest) ([]toolscontract.NodeInfo, error) {
	t.Helper()
	var result toolscontract.NodeCatalogResult
	err := state.WithCodeIndexService(t.Context(), func(service *codequery.Service) error {
		var err error
		result, err = service.QueryNodes(t.Context(), request)
		return err
	})
	return result.Nodes, err
}
