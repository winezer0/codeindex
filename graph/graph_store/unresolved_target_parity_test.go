package graph_store_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/codeindex/tools/queryprojection"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func TestNativeUnresolvedTargetBackendParity(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			ctx := t.Context()
			var store graph_store.ContextGraphWriter = graph_memory.New()
			dbPath := filepath.Join(t.TempDir(), "graph.sqlite")
			if backend == "sqlite" {
				db, err := graph_sqlite.Open(dbPath)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = db.Close() })
				store = db
			}
			scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
			if err != nil {
				t.Fatal(err)
			}
			if db, ok := store.(*graph_sqlite.Store); ok {
				if err := db.SetRepoIndexStateContext(ctx, graph_store.RepoIndexState{
					ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".",
					AnalysisContractSnapshot: analysiscontract.ContractSnapshot(),
				}); err != nil {
					t.Fatal(err)
				}
			}
			caller := &basetypes.Node{Kind: basetypes.KindFunction, Name: "caller", Language: basetypes.LanguageGo,
				WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ScopeID: scopeID}
			caller.InitNodeID()
			if err := store.AddNodeContext(ctx, caller); err != nil {
				t.Fatal(err)
			}
			target := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "consume", PkgName: "example.test/fixture",
				Language: basetypes.LanguageGo, ScopeID: scopeID}
			target.ID = target.NativeNodeID()
			edge := &basetypes.Edge{From: caller.ID, To: target.ID, Kind: basetypes.EdgeCalls, SourceFile: "fixture.go", Line: 4, UnresolvedTarget: target.Clone()}
			if err := graph_store.ValidateScopedPersistedEdges([]*basetypes.Edge{edge}); err != nil {
				t.Fatalf("virtual endpoint should be valid in To: %v", err)
			}
			if err := store.AddEdgeContext(ctx, edge); err != nil {
				t.Fatal(err)
			}
			bad := basetypes.CloneEdgeWithMeta(edge, nil)
			bad.UnresolvedTarget.Name = "different"
			if err := store.AddEdgeContext(ctx, bad); err == nil {
				t.Fatal("accepted unrelated facts for the same ID")
			}
			if db, ok := store.(*graph_sqlite.Store); ok {
				if err := db.Close(); err != nil {
					t.Fatal(err)
				}
				reopened, err := graph_sqlite.OpenReadOnly(dbPath)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = reopened.Close() })
				store = reopened
			}
			edges, err := graph_store.ReadUnresolvedCallSnapshot(ctx, store)
			if err != nil || len(edges) != 1 {
				t.Fatalf("unresolved calls = %d, err = %v", len(edges), err)
			}
			if edges[0].To != target.ID || !edges[0].TargetIdentity().SameNodeIdentity(target) {
				t.Fatalf("wrong endpoint after storage: %#v", edges[0])
			}
			result := queryprojection.EdgeInfoFromEdge(edges[0])
			copy := toolscontract.CloneEdgeInfo(result)
			if copy.UnresolvedTarget == nil || copy.ResolutionState != "unresolved" {
				t.Fatalf("query result lost virtual endpoint facts: %#v", copy)
			}
			copy.UnresolvedTarget.Name = "changed"
			if result.UnresolvedTarget.Name != "consume" || edges[0].UnresolvedTarget.Name != "consume" {
				t.Fatal("query result shares mutable endpoint facts")
			}
		})
	}
}
