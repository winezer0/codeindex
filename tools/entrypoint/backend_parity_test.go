package entrypoint

import (
	"context"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func TestEntrypointsMemorySQLiteParityForRouteContracts(t *testing.T) {
	ctx := context.Background()
	route := testNode("routes::GET /", basetypes.KindContract, "GET /", "routes.go", 1)
	route.Meta = map[string]any{basetypes.MetaContractType: basetypes.ContractHTTP, basetypes.MetaRole: string(basetypes.ContractRoleProvider)}
	handler := testNode("routes::Handle", basetypes.KindFunction, "Handle", "routes.go", 2)
	closure := testNode("routes::lambda", basetypes.KindClosure, "lambda", "routes.go", 3)
	nodes := []*basetypes.Node{route, handler, closure}
	edges := []*basetypes.Edge{testEdge(handler.ID, route.ID, basetypes.EdgeProvides, 2), testEdge(closure.ID, route.ID, basetypes.EdgeProvides, 3)}
	applySQLiteScope(t, nodes, edges)

	memory := graph_memory.New()
	if err := memory.AddBatchContext(ctx, nodes, edges); err != nil {
		t.Fatalf("memory AddBatchContext: %v", err)
	}
	sqlite, err := graph_sqlite.Open(":memory:")
	if err != nil {
		t.Fatalf("Open SQLite: %v", err)
	}
	t.Cleanup(func() { _ = sqlite.Close() })
	registerSQLiteContract(t, sqlite)
	if err := sqlite.AddBatchContext(ctx, nodes, edges); err != nil {
		t.Fatalf("sqlite AddBatchContext: %v", err)
	}

	request := toolscontract.FindEntrypointsRequest{IncludeModules: true}
	memoryFindings, _, _, err := NewResolver(memory).Resolve(ctx, request)
	if err != nil {
		t.Fatalf("memory Resolve: %v", err)
	}
	sqliteFindings, _, _, err := NewResolver(sqlite).Resolve(ctx, request)
	if err != nil {
		t.Fatalf("sqlite Resolve: %v", err)
	}
	if !reflect.DeepEqual(memoryFindings, sqliteFindings) {
		t.Fatalf("entrypoint results differ:\nmemory=%+v\nsqlite=%+v", memoryFindings, sqliteFindings)
	}
	if got := entrypointIDs(memoryFindings); len(got) != 1 || got[0] != route.ID {
		t.Fatalf("entrypoints = %v, want route contract %q", got, route.ID)
	}
}

func registerSQLiteContract(t testing.TB, store *graph_sqlite.Store) {
	t.Helper()
	scopeID, err := scope.BuildScopeID("workspace-query", "repo-query", ".")
	if err != nil {
		t.Fatalf("build test scope: %v", err)
	}
	if err := store.SetRepoIndexStateContext(context.Background(), graph_store.RepoIndexState{ScopeID: scopeID, WorkspaceID: "workspace-query", RepoPrefix: "repo-query", ProjectID: ".", AnalysisContractSnapshot: analysiscontract.ContractSnapshot()}); err != nil {
		t.Fatalf("register analysis contract: %v", err)
	}
}

func applySQLiteScope(t testing.TB, nodes []*basetypes.Node, edges []*basetypes.Edge) {
	t.Helper()
	scopeID, err := scope.BuildScopeID("workspace-query", "repo-query", ".")
	if err != nil {
		t.Fatalf("build test scope: %v", err)
	}
	idMap := make(map[string]string, len(nodes))
	for _, node := range nodes {
		if node == nil {
			continue
		}
		oldID := node.ID
		node.WorkspaceID = "workspace-query"
		node.RepoPrefix = "repo-query"
		node.ProjectID = "."
		node.ScopeID = scopeID
		node.InitNodeID()
		if oldID != "" && oldID != node.ID {
			idMap[oldID] = node.ID
		}
	}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		if id, ok := idMap[edge.From]; ok {
			edge.From = id
		}
		if id, ok := idMap[edge.To]; ok {
			edge.To = id
		}
	}
}
