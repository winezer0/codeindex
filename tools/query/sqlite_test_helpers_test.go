package query

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func registerQuerySQLiteContract(t testing.TB, store *graph_sqlite.Store) {
	t.Helper()
	scopeID, err := scope.BuildScopeID("workspace-query", "repo-query", ".")
	if err != nil {
		t.Fatalf("build query test scope: %v", err)
	}
	if err := store.SetRepoIndexStateContext(context.Background(), graph_store.RepoIndexState{
		ScopeID: scopeID, WorkspaceID: "workspace-query", RepoPrefix: "repo-query", ProjectID: ".",
		ExtractorVersions: analysiscontract.ContractSnapshot(),
	}); err != nil {
		t.Fatalf("register query test analysis contract: %v", err)
	}
}

func applyQuerySQLiteScope(t testing.TB, nodes []*basetypes.Node) {
	t.Helper()
	scopeID, err := scope.BuildScopeID("workspace-query", "repo-query", ".")
	if err != nil {
		t.Fatalf("build query test scope: %v", err)
	}
	for _, node := range nodes {
		if node == nil {
			continue
		}
		node.WorkspaceID = "workspace-query"
		node.RepoPrefix = "repo-query"
		node.ProjectID = "."
		node.ScopeID = scopeID
	}
}
