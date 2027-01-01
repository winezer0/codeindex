package calltarget

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/dynamicdispatch"
)

func TestResolveAllPreservesDynamicImportedCallBoundary(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	scopeID, err := scope.BuildScopeID("workspace", "repo", "project")
	if err != nil {
		t.Fatal(err)
	}
	codeScope := scope.CodeScope{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: scopeID}
	if err := graph.RegisterScopeContext(ctx, codeScope); err != nil {
		t.Fatal(err)
	}
	caller := scopedDynamicNode(codeScope, basetypes.KindFunction, "handler", "src/main.ts", "")
	candidate := scopedDynamicNode(codeScope, basetypes.KindMethod, "run", "src/a.ts", "Service")
	target := basetypes.ToNode{NodeKind: basetypes.KindMethod, Method: "run", PkgName: "./a", ImportType: basetypes.ImportTypeModule, Language: basetypes.LanguageTypeScript, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID}
	edge := &basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Origin: basetypes.OriginSpeculative, Meta: map[string]any{basetypes.MetaImportPath: "./a", basetypes.MetaImportLocalName: "api", basetypes.MetaImportedName: "*"}}
	edge.SetTarget(target)
	dynamicdispatch.StampFact(edge, basetypes.DynamicCallFact{Mechanism: basetypes.DynamicMechanismDynamicProperty, Key: "run", KeyKind: basetypes.DynamicKeyLiteral, Receiver: "api"})
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{caller, candidate}, []*basetypes.Edge{edge}); err != nil {
		t.Fatal(err)
	}
	if _, err := New(graph).ResolveAllResult(ctx); err != nil {
		t.Fatal(err)
	}
	edges, err := graph_store.ReadEdgesByKindStrict(ctx, graph, basetypes.EdgeCalls)
	if err != nil {
		t.Fatal(err)
	}
	for stored := range edges {
		if stored.To != edge.To || !stored.HasUnresolvedTarget() {
			t.Fatalf("dynamic target = %q, want original unresolved target %q", stored.To, edge.To)
		}
		return
	}
	t.Fatal("expected dynamic call edge")
}
func scopedDynamicNode(codeScope scope.CodeScope, kind basetypes.NodeKind, name, filePath, typeName string) *basetypes.Node {
	node := &basetypes.Node{Kind: kind, Name: name, FilePath: filePath, Language: basetypes.LanguageTypeScript, TypeName: typeName, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID}
	node.InitNodeID()
	return node
}
