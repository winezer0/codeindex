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
		AnalysisContractSnapshot: `{"__codeindex_context_contract":1}`,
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
		AnalysisContractSnapshot: analysiscontract.ContractSnapshot(),
	}); err != nil {
		_ = store.Close()
		t.Fatal(err)
	}
	// Registered scopes without index state must not invalidate another scope's contract.
	pending := scope.CodeScope{WorkspaceID: "workspace", RepoPrefix: "pending", ProjectID: "."}
	pending.ScopeID, err = scope.BuildScopeID(pending.WorkspaceID, pending.RepoPrefix, pending.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RegisterScopeContext(context.Background(), pending); err != nil {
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
func TestReadOnlyRejectsMissingAnalysisContract(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing-contract.sqlite")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenReadOnly(filepath.ToSlash(path)); err == nil {
		t.Fatal("missing analysis contract was accepted")
	}
}
func TestReadOnlyRejectsStaleAnalysisContractInAnyScope(t *testing.T) {
	firstScope, err := scope.BuildScopeID("workspace", "repo-a", ".")
	if err != nil {
		t.Fatal(err)
	}
	secondScope, err := scope.BuildScopeID("workspace", "repo-b", ".")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "multi-scope.sqlite")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetRepoIndexStateContext(context.Background(), graph_store.RepoIndexState{
		ScopeID: firstScope, WorkspaceID: "workspace", RepoPrefix: "repo-a", ProjectID: ".",
		AnalysisContractSnapshot: analysiscontract.ContractSnapshot(),
	}); err != nil {
		_ = store.Close()
		t.Fatal(err)
	}
	if err := store.SetRepoIndexStateContext(context.Background(), graph_store.RepoIndexState{
		ScopeID: secondScope, WorkspaceID: "workspace", RepoPrefix: "repo-b", ProjectID: ".",
		AnalysisContractSnapshot: `{"__codeindex_context_contract":1}`,
	}); err != nil {
		_ = store.Close()
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenReadOnly(filepath.ToSlash(path)); err == nil {
		t.Fatal("stale analysis contract in a secondary scope was accepted")
	}
}
