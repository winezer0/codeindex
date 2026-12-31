package calltarget

import (
	"context"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestResolveArgOfByCallsiteFollowsResolvedCall verifies that argument ownership follows the calls target at the same callsite.
func TestResolveArgOfByCallsiteFollowsResolvedCall(t *testing.T) {
	store := newTestStore()
	target := basetypes.ToNode{
		NodeKind:   basetypes.KindMethod,
		Name:       "run",
		Method:     "run",
		PkgName:    "SpringApplication",
		TypeName:   "SpringApplication",
		Language:   basetypes.LanguageJava,
		IsResolved: true,
	}.InitToNodeID()
	argTarget := basetypes.ToNode{
		NodeKind:   basetypes.KindFunction,
		Name:       "run",
		Language:   basetypes.LanguageJava,
		IsResolved: false,
	}.InitToNodeID()
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("fn_main", basetypes.KindMethod, "main", "Application.java", "testdata.java"),
			makeNode("param_args", basetypes.KindParam, "args", "Application.java", "testdata.java"),
			makeNode("method_local_run", basetypes.KindMethod, "run", "cmd_exec/InterfaceImpl.java", "testdata.java.cmd_exec"),
		},
		[]*basetypes.Edge{
			{From: "fn_main", To: target, Kind: basetypes.EdgeCalls, SourceFile: "Application.java", Line: 9, Origin: basetypes.OriginASTInferred},
			{From: "param_args", To: argTarget, Kind: basetypes.EdgeArgOf, SourceFile: "Application.java", Line: 9},
		},
	)
	count := mustResolveAll(t, New(store))
	if count == 0 {
		t.Fatal("expected arg_of callsite alignment")
	}
	if findEdge(store, "param_args", target, basetypes.EdgeArgOf) == nil {
		t.Fatal("arg_of should point to the same target as the call edge")
	}
	if findEdge(store, "param_args", "method_local_run", basetypes.EdgeArgOf) != nil {
		t.Fatal("arg_of must not text-match to local InterfaceImpl.run")
	}
}

// TestResolveArgOfByCallsitePromotesSameTarget verifies that same-target argument ownership edges synchronize the call edge's origin and confidence.
func TestResolveArgOfByCallsitePromotesSameTarget(t *testing.T) {
	store := newTestStore()
	target := basetypes.ToNode{
		NodeKind:   basetypes.KindMethod,
		Name:       "exec",
		Method:     "exec",
		PkgName:    "common",
		TypeName:   "VulnParent",
		Language:   basetypes.LanguageCpp,
		IsResolved: true,
	}.InitToNodeID()
	argEdge := makeEdge("param_cmd", target, basetypes.EdgeArgOf)
	argEdge.SourceFile = "cmd_exec/InterfaceImpl.cpp"
	argEdge.Line = 5
	argEdge.Origin = basetypes.OriginTextMatched
	argEdge.Meta = map[string]any{
		basetypes.MetaCandidateCount:    1,
		basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: target}},
	}
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("method_run", basetypes.KindMethod, "run", "cmd_exec/InterfaceImpl.cpp", "cmd_exec"),
			{ID: target, Kind: basetypes.KindMethod, Name: "exec", FilePath: "common/VulnParent.cpp", PkgName: "common", TypeName: "VulnParent", Language: basetypes.LanguageCpp},
			makeNode("param_cmd", basetypes.KindParam, "cmd", "cmd_exec/InterfaceImpl.cpp", "cmd_exec"),
		},
		[]*basetypes.Edge{
			{From: "method_run", To: target, Kind: basetypes.EdgeCalls, SourceFile: "cmd_exec/InterfaceImpl.cpp", Line: 5, Origin: basetypes.OriginASTResolved},
			argEdge,
		},
	)
	ctx := mustBuildResolverContext(t, t.Context(), store)
	if !New(store).resolveArgOfByCallsite(ctx, argEdge, "exec") {
		t.Fatal("expected arg_of promotion from the already confirmed structural call")
	}
	resolved := argEdge
	if resolved.To != target {
		t.Fatal("arg_of edge should keep the same target")
	}
	if resolved.Origin != basetypes.OriginASTResolved {
		t.Fatalf("expected ast_resolved origin, got %s", resolved.Origin)
	}
	if basetypes.HasCandidateEvidence(resolved) {
		t.Fatal("arg_of must not retain candidates absent from its resolved call")
	}
}

// TestResolveArgOfByCallsiteRejectsDistinctSameNameTargets verifies callsite fallback remains conservative.
func TestResolveArgOfByCallsiteRejectsDistinctSameNameTargets(t *testing.T) {
	first := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Write", PkgName: "a", Language: basetypes.LanguageGo, IsResolved: true}.InitToNodeID()
	second := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Write", PkgName: "b", Language: basetypes.LanguageGo, IsResolved: true}.InitToNodeID()
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Write", Language: basetypes.LanguageGo}.InitToNodeID()
	edge := &basetypes.Edge{From: "arg", To: unresolved, Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 8}
	ctx := &ResolverContext{callsBySite: buildCallsiteIndex([]*basetypes.Edge{
		{To: first, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 8},
		{To: second, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 8},
	})}
	if New(newTestStore()).resolveArgOfByCallsite(ctx, edge, "Write") {
		t.Fatal("ambiguous same-name calls must not resolve arg_of")
	}
	if edge.To != unresolved {
		t.Fatalf("argument target = %s, want %s", edge.To, unresolved)
	}
}

// TestResolveReturnsToByCallsitePromotesSameSource verifies that returns-to edges synchronize the call edge's origin and confidence at the same callsite.
func TestResolveReturnsToByCallsitePromotesSameSource(t *testing.T) {
	store := newTestStore()
	returnsEdge := makeEdge("method_parent_exec", "local_result", basetypes.EdgeReturnsTo)
	returnsEdge.SourceFile = "cmd_exec/InterfaceImpl.java"
	returnsEdge.Line = 9
	returnsEdge.Origin = basetypes.OriginTextMatched
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("method_run", basetypes.KindMethod, "run", "cmd_exec/InterfaceImpl.java", "cmd_exec"),
			makeNode("method_parent_exec", basetypes.KindMethod, "exec", "common/VulnParent.java", "common"),
			makeNode("local_result", basetypes.KindLocal, "result", "cmd_exec/InterfaceImpl.java", "cmd_exec"),
		},
		[]*basetypes.Edge{
			{From: "method_run", To: "method_parent_exec", Kind: basetypes.EdgeCalls, SourceFile: "cmd_exec/InterfaceImpl.java", Line: 9, Origin: basetypes.OriginASTResolved},
			returnsEdge,
		},
	)
	count := mustResolveAll(t, New(store))
	if count != 1 {
		t.Fatalf("expected returns_to promotion, got %d", count)
	}
	resolved := findEdge(store, "method_parent_exec", "local_result", basetypes.EdgeReturnsTo)
	if resolved == nil {
		t.Fatal("returns_to edge should keep the same endpoints")
	}
	if resolved.Origin != basetypes.OriginASTResolved {
		t.Fatalf("expected ast_resolved origin, got %s", resolved.Origin)
	}
}
