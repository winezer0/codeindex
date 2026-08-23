package graph_sqlite

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
)

func TestReadOnlyRejectsStaleAnalysisContract(t *testing.T) {
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "contract.sqlite")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetRepoIndexStateContext(context.Background(), graph_store.RepoIndexState{
		ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".",
		ExtractorVersions: `{"__codeindex_context_contract":1}`,
	}); err != nil {
		_ = store.Close()
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenReadOnly(filepath.ToSlash(path)); err == nil {
		t.Fatal("stale analysis contract was accepted")
	}

	path = filepath.Join(t.TempDir(), "current.sqlite")
	store, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetRepoIndexStateContext(context.Background(), graph_store.RepoIndexState{
		ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".",
		ExtractorVersions: analysiscontract.ContractSnapshot(),
	}); err != nil {
		_ = store.Close()
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reader, err := OpenReadOnly(filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	_ = reader.Close()
}
