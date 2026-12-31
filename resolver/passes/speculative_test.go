package passes

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	langimports "github.com/winezer0/parser/languages/langutils/imports"
	"github.com/winezer0/parser/modelutils/dynamicdispatch"
)

func TestResolveSpeculativeDispatchPersistsEvidenceWithoutCandidateEdges(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	callerID := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "caller", Language: basetypes.LanguageGo, IsResolved: true}.InitToNodeID()
	runID := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", TypeName: "Runner", Language: basetypes.LanguageGo, IsResolved: true}.InitToNodeID()
	unknown := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", IsResolved: false}.InitToNodeID()
	edge := &basetypes.Edge{From: callerID, To: unknown, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative,
		Meta: map[string]any{},
	}
	dynamicdispatch.StampFact(edge, basetypes.DynamicCallFact{Mechanism: basetypes.DynamicMechanismReflection, Expression: `v.MethodByName("Run")`, Key: "Run", KeyKind: basetypes.DynamicKeyLiteral})
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{
		{ID: callerID, Kind: basetypes.KindFunction, Name: "caller", Language: basetypes.LanguageGo},
		{ID: runID, Kind: basetypes.KindMethod, Name: "Run", TypeName: "Runner", Language: basetypes.LanguageGo},
		{ID: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", TypeName: "Other", Language: basetypes.LanguageGo, IsResolved: true}.InitToNodeID(), Kind: basetypes.KindMethod, Name: "Run", TypeName: "Other", Language: basetypes.LanguageGo},
	}, []*basetypes.Edge{edge}); err != nil {
		t.Fatal(err)
	}
	changed, err := ResolveSpeculativeDispatch(ctx, graph)
	if err != nil {
		t.Fatal(err)
	}
	if changed != 1 {
		stored, readErr := graph_store.ReadAllEdgesStrict(ctx, graph)
		if readErr != nil {
			t.Fatal(readErr)
		}
		candidates, candidateErr := findByName(ctx, graph, "Run")
		if candidateErr != nil {
			t.Fatal(candidateErr)
		}
		t.Fatalf("changed = %d, edges = %+v, candidates = %+v, fact = %+v", changed, stored, candidates, dynamicdispatch.FactFromEdge(edge))
	}
	edges, err := graph_store.ReadAllEdgesStrict(ctx, graph)
	if err != nil {
		t.Fatal(err)
	}
	if len(edges) != 1 {
		t.Fatalf("edge count = %d, want one persisted call edge", len(edges))
	}
	ids := candidateEvidenceIDs(edges[0])
	if len(ids) != 2 {
		t.Fatalf("candidate ids = %#v", ids)
	}
	if edges[0].Meta[basetypes.MetaResolverReason] != basetypes.ResolverReasonSpeculativeDispatch {
		t.Fatalf("resolver reason = %#v", edges[0].Meta[basetypes.MetaResolverReason])
	}
	changed, err = ResolveSpeculativeDispatch(ctx, graph)
	if err != nil {
		t.Fatal(err)
	}
	if changed != 0 {
		t.Fatalf("second run changed = %d, want idempotent zero", changed)
	}
}
func TestResolveSpeculativeDispatchResolvesCrossFileConstantKey(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	callerID := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "caller", Language: basetypes.LanguageGo, IsResolved: true}.InitToNodeID()
	targetID := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", TypeName: "Runner", Language: basetypes.LanguageGo, IsResolved: true}.InitToNodeID()
	constantID := basetypes.ToNode{NodeKind: basetypes.KindConstant, Name: "METHOD", FilePath: "main.go", Language: basetypes.LanguageGo, IsResolved: true}.InitToNodeID()
	unknown := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "METHOD", IsResolved: false}.InitToNodeID()
	edge := &basetypes.Edge{From: callerID, To: unknown, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative}
	dynamicdispatch.StampFact(edge, basetypes.DynamicCallFact{Mechanism: basetypes.DynamicMechanismReflection, Key: "METHOD", KeyKind: basetypes.DynamicKeyConstant})
	nodes := []*basetypes.Node{
		{ID: callerID, Kind: basetypes.KindFunction, Name: "caller", Language: basetypes.LanguageGo},
		{ID: targetID, Kind: basetypes.KindMethod, Name: "Run", TypeName: "Runner", Language: basetypes.LanguageGo},
		{ID: constantID, Kind: basetypes.KindConstant, Name: "METHOD", FilePath: "main.go", Language: basetypes.LanguageGo, Meta: map[string]any{basetypes.MetaValue: `"Run"`}},
	}
	if err := graph.AddBatchContext(ctx, nodes, []*basetypes.Edge{edge}); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveSpeculativeDispatch(ctx, graph); err != nil {
		t.Fatal(err)
	}
	resolved, err := graph_store.ReadAllEdgesStrict(ctx, graph)
	if err != nil {
		t.Fatal(err)
	}
	evidence := candidateEvidenceFromMeta(resolved[0].Meta[basetypes.MetaCandidateEvidence])
	if len(resolved) != 1 || len(evidence) != 1 || evidence[0].CandidateID != targetID {
		t.Fatalf("constant candidates = %#v", resolved)
	}
}
func TestResolveSpeculativeDispatchReadsConstantSidecar(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	if err != nil {
		t.Fatal(err)
	}
	callerID := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "caller", Language: basetypes.LanguageGo, ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", IsResolved: true}.InitToNodeID()
	targetID := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", Language: basetypes.LanguageGo, ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", IsResolved: true}.InitToNodeID()
	constantID := basetypes.ToNode{NodeKind: basetypes.KindConstant, Name: "METHOD", FilePath: "main.go", Language: basetypes.LanguageGo, ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", IsResolved: true}.InitToNodeID()
	unknown := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "METHOD", ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", IsResolved: false}.InitToNodeID()
	edge := &basetypes.Edge{From: callerID, To: unknown, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative}
	dynamicdispatch.StampFact(edge, basetypes.DynamicCallFact{Mechanism: basetypes.DynamicMechanismReflection, Key: "METHOD", KeyKind: basetypes.DynamicKeyConstant})
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{
		{ID: callerID, Kind: basetypes.KindFunction, Name: "caller", Language: basetypes.LanguageGo, ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."},
		{ID: targetID, Kind: basetypes.KindMethod, Name: "Run", Language: basetypes.LanguageGo, ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."},
		{ID: constantID, Kind: basetypes.KindConstant, Name: "METHOD", FilePath: "main.go", Language: basetypes.LanguageGo, ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."},
	}, []*basetypes.Edge{edge}); err != nil {
		t.Fatal(err)
	}
	if err := graph.BulkSetConstantValuesContext(ctx, scopeID, []graph_store.ConstantValueRow{{NodeID: constantID, FilePath: "main.go", Value: "Run"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveSpeculativeDispatch(ctx, graph); err != nil {
		t.Fatal(err)
	}
	resolved, err := graph_store.ReadAllEdgesStrict(ctx, graph)
	if err != nil {
		t.Fatal(err)
	}
	evidence := candidateEvidenceFromMeta(resolved[0].Meta[basetypes.MetaCandidateEvidence])
	if len(evidence) != 1 || evidence[0].CandidateID != targetID {
		t.Fatalf("sidecar candidates = %#v", resolved)
	}
}
func TestResolveSpeculativeDispatchUsesTypeRelationsForReceiver(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	callerID := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "caller", Language: basetypes.LanguageJava, IsResolved: true}.InitToNodeID()
	childID := basetypes.ToNode{NodeKind: basetypes.KindType, Name: "Child", Language: basetypes.LanguageJava, IsResolved: true}.InitToNodeID()
	parentID := basetypes.ToNode{NodeKind: basetypes.KindType, Name: "Parent", Language: basetypes.LanguageJava, IsResolved: true}.InitToNodeID()
	methodID := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", TypeName: "Parent", Language: basetypes.LanguageJava, IsResolved: true}.InitToNodeID()
	unknown := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", TypeName: "Child", Language: basetypes.LanguageJava, IsResolved: false}.InitToNodeID()
	edge := &basetypes.Edge{From: callerID, To: unknown, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative}
	dynamicdispatch.StampFact(edge, basetypes.DynamicCallFact{Mechanism: basetypes.DynamicMechanismReflection, Key: "Run", KeyKind: basetypes.DynamicKeyLiteral, ReceiverType: basetypes.TypeEvidence{Name: "Child", Level: basetypes.TypeEvidenceDeclared}})
	relations := []*basetypes.Edge{{From: childID, To: parentID, Kind: basetypes.EdgeExtends}}
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{
		{ID: callerID, Kind: basetypes.KindFunction, Name: "caller", Language: basetypes.LanguageJava},
		{ID: childID, Kind: basetypes.KindType, Name: "Child", Language: basetypes.LanguageJava},
		{ID: parentID, Kind: basetypes.KindType, Name: "Parent", Language: basetypes.LanguageJava},
		{ID: methodID, Kind: basetypes.KindMethod, Name: "Run", TypeName: "Parent", Language: basetypes.LanguageJava},
	}, append(relations, edge)); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveSpeculativeDispatch(ctx, graph); err != nil {
		t.Fatal(err)
	}
	resolved, err := graph_store.ReadAllEdgesStrict(ctx, graph)
	if err != nil {
		t.Fatal(err)
	}
	for _, candidate := range candidateEvidenceFromMeta(resolved[0].Meta[basetypes.MetaCandidateEvidence]) {
		if candidate.CandidateID == methodID {
			return
		}
	}
	t.Fatalf("relation candidates = %#v", resolved)
}
func TestResolveSpeculativeDispatchUsesImportedReceiverPath(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	codeScope := dynamicDispatchTestScope(t)
	if err := graph.RegisterScopeContext(ctx, codeScope); err != nil {
		t.Fatal(err)
	}
	caller := dynamicDispatchTestNode(codeScope, basetypes.KindFunction, "handler", "src/main.ts", "")
	first := dynamicDispatchTestNode(codeScope, basetypes.KindMethod, "run", "src/a.ts", "Service")
	second := dynamicDispatchTestNode(codeScope, basetypes.KindMethod, "run", "src/b.ts", "Service")
	first.UnitID = "typescript-module-a"
	second.UnitID = "typescript-module-b"
	target := basetypes.ToNode{NodeKind: basetypes.KindMethod, Method: "run", Language: basetypes.LanguageTypeScript, ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID}.InitToNodeID()
	edge := &basetypes.Edge{From: caller.ID, To: target, Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Origin: basetypes.OriginSpeculative}
	dynamicdispatch.StampFact(edge, basetypes.DynamicCallFact{Mechanism: basetypes.DynamicMechanismDynamicProperty, Key: "run", KeyKind: basetypes.DynamicKeyLiteral, Receiver: "api"})
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{caller, first, second}, []*basetypes.Edge{edge}); err != nil {
		t.Fatal(err)
	}
	if err := graph.ReplaceImportBindingsInScopeContext(ctx, codeScope, caller.FilePath, []graph_store.ImportBinding{{FilePath: caller.FilePath, Language: basetypes.LanguageTypeScript, ImportSiteID: basetypes.BuildImportSiteID(basetypes.ImportBindingSourceParserHeuristic, caller.FilePath, 1, 1), RawImportPath: "./a", ImportPath: "./a", LocalName: "api", ImportedName: "*", StartLine: 1, BindingKind: basetypes.ImportBindingKindNamespace, UnitHint: langimports.ImportCodeUnitHint(basetypes.LanguageTypeScript, "./a", "*", basetypes.ImportBindingKindNamespace), TargetUnitID: first.UnitID, ResolutionState: basetypes.ResolutionResolved, ResolutionSource: basetypes.ImportBindingSourceParserHeuristic, Origin: basetypes.OriginASTResolved}}); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveSpeculativeDispatch(ctx, graph); err != nil {
		t.Fatal(err)
	}
	edges, err := graph_store.ReadEdgesByKindStrict(ctx, graph, basetypes.EdgeCalls)
	if err != nil {
		t.Fatal(err)
	}
	for stored := range edges {
		ids := candidateEvidenceIDs(stored)
		if len(ids) != 1 || ids[0] != first.ID {
			t.Fatalf("candidate ids = %#v, want [%s]", ids, first.ID)
		}
		if !basetypes.IsUnresolvedTarget(stored.To) {
			t.Fatalf("dynamic target = %q, want unresolved", stored.To)
		}
		return
	}
	t.Fatal("expected dynamic call edge")
}
func TestResolveSpeculativeDispatchKeepsImportedTypeImplementationsBounded(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	codeScope := dynamicDispatchTestScope(t)
	if err := graph.RegisterScopeContext(ctx, codeScope); err != nil {
		t.Fatal(err)
	}
	caller := dynamicDispatchTestNode(codeScope, basetypes.KindFunction, "handler", "src/main.ts", "")
	first := dynamicDispatchTestNode(codeScope, basetypes.KindMethod, "run", "src/a.ts", "Service")
	second := dynamicDispatchTestNode(codeScope, basetypes.KindMethod, "run", "src/b.ts", "Service")
	first.UnitID = "typescript-contracts"
	second.UnitID = "typescript-contracts"
	target := basetypes.ToNode{NodeKind: basetypes.KindMethod, Method: "run", Language: basetypes.LanguageTypeScript, ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID}.InitToNodeID()
	edge := &basetypes.Edge{From: caller.ID, To: target, Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Origin: basetypes.OriginSpeculative}
	dynamicdispatch.StampFact(edge, basetypes.DynamicCallFact{Mechanism: basetypes.DynamicMechanismDynamicProperty, Key: "run", KeyKind: basetypes.DynamicKeyLiteral, Receiver: "service", ReceiverType: basetypes.TypeEvidence{Name: "AService", Level: basetypes.TypeEvidenceDeclared}})
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{caller, first, second}, []*basetypes.Edge{edge}); err != nil {
		t.Fatal(err)
	}
	if err := graph.ReplaceImportBindingsInScopeContext(ctx, codeScope, caller.FilePath, []graph_store.ImportBinding{{FilePath: caller.FilePath, Language: basetypes.LanguageTypeScript, ImportSiteID: basetypes.BuildImportSiteID(basetypes.ImportBindingSourceParserHeuristic, caller.FilePath, 1, 1), RawImportPath: "./contracts", ImportPath: "./contracts", LocalName: "AService", ImportedName: "Service", StartLine: 1, BindingKind: basetypes.ImportBindingKindNamed, UnitHint: langimports.ImportCodeUnitHint(basetypes.LanguageTypeScript, "./contracts", "Service", basetypes.ImportBindingKindNamed), TargetUnitID: first.UnitID, ResolutionState: basetypes.ResolutionResolved, ResolutionSource: basetypes.ImportBindingSourceParserHeuristic, Origin: basetypes.OriginASTResolved}}); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveSpeculativeDispatch(ctx, graph); err != nil {
		t.Fatal(err)
	}
	edges, err := graph_store.ReadEdgesByKindStrict(ctx, graph, basetypes.EdgeCalls)
	if err != nil {
		t.Fatal(err)
	}
	for stored := range edges {
		ids := candidateEvidenceIDs(stored)
		if len(ids) != 2 || ids[0] != first.ID || ids[1] != second.ID {
			t.Fatalf("candidate ids = %#v, want both compatible implementations", ids)
		}
		return
	}
	t.Fatal("expected dynamic call edge")
}

func candidateEvidenceIDs(edge *basetypes.Edge) []string {
	values, _ := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
	result := make([]string, 0, len(values))
	for _, value := range values {
		result = append(result, value.CandidateID)
	}
	return result
}
func dynamicDispatchTestScope(t *testing.T) scope.CodeScope {
	t.Helper()
	scopeID, err := scope.BuildScopeID("workspace", "repo", "project")
	if err != nil {
		t.Fatal(err)
	}
	return scope.CodeScope{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: scopeID}
}
func dynamicDispatchTestNode(codeScope scope.CodeScope, kind basetypes.NodeKind, name, filePath, typeName string) *basetypes.Node {
	node := &basetypes.Node{Kind: kind, Name: name, FilePath: filePath, Language: basetypes.LanguageTypeScript, TypeName: typeName, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID}
	node.InitNodeID()
	return node
}
