package passes

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func TestResolveSpeculativeDispatchPersistsEvidenceWithoutCandidateEdges(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	callerID := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "caller", Language: basetypes.LanguageGo, IsResolved: true}.ToNodeID()
	runID := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", TypeName: "Runner", Language: basetypes.LanguageGo, IsResolved: true}.ToNodeID()
	unknown := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", IsResolved: false}.ToNodeID()
	edge := &basetypes.Edge{From: callerID, To: unknown, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative,
		Meta: map[string]any{},
	}
	basetypes.StampDynamicCallFact(edge, basetypes.DynamicCallFact{Mechanism: basetypes.DynamicMechanismReflection, Expression: `v.MethodByName("Run")`, Key: "Run", KeyKind: basetypes.DynamicKeyLiteral})
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{
		{ID: callerID, Kind: basetypes.KindFunction, Name: "caller", Language: basetypes.LanguageGo},
		{ID: runID, Kind: basetypes.KindMethod, Name: "Run", TypeName: "Runner", Language: basetypes.LanguageGo},
		{ID: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", TypeName: "Other", Language: basetypes.LanguageGo, IsResolved: true}.ToNodeID(), Kind: basetypes.KindMethod, Name: "Run", TypeName: "Other", Language: basetypes.LanguageGo},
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
		t.Fatalf("changed = %d, edges = %+v, candidates = %+v, fact = %+v", changed, stored, candidates, basetypes.DynamicCallFactFromEdge(edge))
	}
	edges, err := graph_store.ReadAllEdgesStrict(ctx, graph)
	if err != nil {
		t.Fatal(err)
	}
	if len(edges) != 1 {
		t.Fatalf("edge count = %d, want one persisted call edge", len(edges))
	}
	got := edges[0].Meta[basetypes.MetaCandidateIDs]
	ids, ok := got.([]string)
	if !ok || len(ids) != 2 {
		t.Fatalf("candidate ids = %#v", got)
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
	callerID := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "caller", Language: basetypes.LanguageGo, IsResolved: true}.ToNodeID()
	targetID := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", TypeName: "Runner", Language: basetypes.LanguageGo, IsResolved: true}.ToNodeID()
	constantID := basetypes.ToNode{NodeKind: basetypes.KindConstant, Name: "METHOD", Language: basetypes.LanguageGo, IsResolved: true}.ToNodeID()
	unknown := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "METHOD", IsResolved: false}.ToNodeID()
	edge := &basetypes.Edge{From: callerID, To: unknown, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative}
	basetypes.StampDynamicCallFact(edge, basetypes.DynamicCallFact{Mechanism: basetypes.DynamicMechanismReflection, Key: "METHOD", KeyKind: basetypes.DynamicKeyConstant})
	nodes := []*basetypes.Node{
		{ID: callerID, Kind: basetypes.KindFunction, Name: "caller", Language: basetypes.LanguageGo},
		{ID: targetID, Kind: basetypes.KindMethod, Name: "Run", TypeName: "Runner", Language: basetypes.LanguageGo},
		{ID: constantID, Kind: basetypes.KindConstant, Name: "METHOD", Language: basetypes.LanguageGo, Meta: map[string]any{basetypes.MetaValue: `"Run"`}},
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
	callerID := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "caller", Language: basetypes.LanguageGo, ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", IsResolved: true}.ToNodeID()
	targetID := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", Language: basetypes.LanguageGo, ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", IsResolved: true}.ToNodeID()
	constantID := basetypes.ToNode{NodeKind: basetypes.KindConstant, Name: "METHOD", Language: basetypes.LanguageGo, ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", IsResolved: true}.ToNodeID()
	unknown := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "METHOD", ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", IsResolved: false}.ToNodeID()
	edge := &basetypes.Edge{From: callerID, To: unknown, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative}
	basetypes.StampDynamicCallFact(edge, basetypes.DynamicCallFact{Mechanism: basetypes.DynamicMechanismReflection, Key: "METHOD", KeyKind: basetypes.DynamicKeyConstant})
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{
		{ID: callerID, Kind: basetypes.KindFunction, Name: "caller", Language: basetypes.LanguageGo, ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."},
		{ID: targetID, Kind: basetypes.KindMethod, Name: "Run", Language: basetypes.LanguageGo, ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."},
		{ID: constantID, Kind: basetypes.KindConstant, Name: "METHOD", Language: basetypes.LanguageGo, ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."},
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
	callerID := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "caller", Language: basetypes.LanguageJava, IsResolved: true}.ToNodeID()
	childID := basetypes.ToNode{NodeKind: basetypes.KindType, Name: "Child", Language: basetypes.LanguageJava, IsResolved: true}.ToNodeID()
	parentID := basetypes.ToNode{NodeKind: basetypes.KindType, Name: "Parent", Language: basetypes.LanguageJava, IsResolved: true}.ToNodeID()
	methodID := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", TypeName: "Parent", Language: basetypes.LanguageJava, IsResolved: true}.ToNodeID()
	unknown := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", TypeName: "Child", Language: basetypes.LanguageJava, IsResolved: false}.ToNodeID()
	edge := &basetypes.Edge{From: callerID, To: unknown, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative}
	basetypes.StampDynamicCallFact(edge, basetypes.DynamicCallFact{Mechanism: basetypes.DynamicMechanismReflection, Key: "Run", KeyKind: basetypes.DynamicKeyLiteral, ReceiverType: basetypes.TypeEvidence{Name: "Child", Level: basetypes.TypeEvidenceDeclared}})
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
