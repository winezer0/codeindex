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

func TestScopedNativeNodesAndEdgesBackendParity(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			ctx := t.Context()
			var store graph_store.ContextGraphWriter = graph_memory.New()
			if backend == "sqlite" {
				db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "native.sqlite"))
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
			node := func(name string) *basetypes.Node {
				result := &basetypes.Node{Kind: basetypes.KindFunction, Name: name, Language: basetypes.LanguageGo,
					WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ScopeID: scopeID}
				result.ID = result.IdentityTarget().NativeNodeID()
				return result
			}
			source, sink, missing := node("source"), node("sink"), node("missing")
			edge := &basetypes.Edge{From: source.ID, To: sink.ID, Kind: basetypes.EdgeCalls}
			if err := store.AddBatchContext(ctx, []*basetypes.Node{source, sink}, []*basetypes.Edge{edge}); err != nil {
				t.Fatal(err)
			}
			changed := graph_store.CloneNode(sink)
			changed.Meta = map[string]any{"fixture": "updated"}
			if err := store.AddNodeContext(ctx, changed); err != nil {
				t.Fatalf("matching native identity must allow metadata updates: %v", err)
			}
			corrupt := graph_store.CloneNode(sink)
			corrupt.Name = "different"
			if err := store.AddNodeContext(ctx, corrupt); err == nil {
				t.Fatal("accepted a node whose fields disagree with its short ID")
			}
			if err := store.AddEdgeContext(ctx, &basetypes.Edge{From: source.ID, To: missing.ID, Kind: basetypes.EdgeCalls}); err == nil {
				t.Fatal("accepted a valid-looking short ID without a persisted target node")
			}
			stored, err := graph_store.ReadNodeStrict(ctx, store, sink.ID)
			if err != nil || stored == nil || stored.Name != "sink" || stored.Meta["fixture"] != "updated" {
				t.Fatalf("stored node after upserts = %#v, err = %v", stored, err)
			}
			edges, err := store.GetOutEdgesContext(ctx, source.ID)
			if err != nil || len(edges) != 1 || edges[0].To != sink.ID {
				t.Fatalf("stored edge after rejected writes = %#v, err = %v", edges, err)
			}
			mutated, err := graph_store.EnsureResolvedTargetAndRetargetEdge(ctx, store, missing, edges[0])
			if err != nil || !mutated {
				t.Fatalf("retarget to native node returned %v, %v", mutated, err)
			}
			if edges[0].To != missing.ID || edges[0].ResolutionState != basetypes.ResolutionResolved {
				t.Fatalf("resolved endpoint = %#v", edges[0])
			}
			if _, err := basetypes.ParseNativeID(missing.ID); err != nil {
				t.Fatalf("retarget replaced native identity: %q", missing.ID)
			}
		})
	}
}
