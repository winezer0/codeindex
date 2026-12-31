package calltarget

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

func TestResolveMethodCall_WithReceiverTypeRejectsSameRepoNameCollision(t *testing.T) {
	store := newTestStore()
	localExec := &basetypes.Node{
		ID:       "method_local_exec",
		Kind:     basetypes.KindMethod,
		Name:     "exec",
		FilePath: "common/VulnParent.java",
		PkgName:  "common",
		TypeName: "VulnParent",
	}
	callTarget := basetypes.ToNode{
		NodeKind:   basetypes.KindMethod,
		Name:       "exec",
		Method:     "exec",
		Language:   basetypes.LanguageJava,
		IsResolved: false,
	}.InitToNodeID()
	callEdge := makeEdge("fn_caller", callTarget, basetypes.EdgeCalls)
	callEdge.Meta = map[string]any{basetypes.MetaReceiverType: "Runtime", basetypes.MetaReceiverEvidence: basetypes.ReceiverEvidenceExplicit}
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("fn_caller", basetypes.KindMethod, "caller", "common/VulnParent.java", "common"),
			localExec,
		},
		[]*basetypes.Edge{callEdge},
	)
	r := New(store)
	count := mustResolveAll(t, r)
	if count != 1 {
		t.Fatalf("expected builtin Runtime.exec resolution, got %d", count)
	}
	if findEdge(store, "fn_caller", "method_local_exec", basetypes.EdgeCalls) != nil {
		t.Fatal("receiver-typed Runtime.exec must not resolve to local VulnParent.exec")
	}
	requireRuntimeBuiltinEdge(t, store, graph_testutil.OutEdges(t, context.Background(), store, "fn_caller"), basetypes.LanguageJava)
}
func TestResolveMethodCall_WithReceiverTypeRejectsImportedWildcardFallback(t *testing.T) {
	store := newTestStore()
	localExec := &basetypes.Node{
		ID:       "method_local_exec",
		Kind:     basetypes.KindMethod,
		Name:     "exec",
		FilePath: "common/VulnParent.java",
		PkgName:  "common",
		TypeName: "VulnParent",
	}
	callTarget := basetypes.ToNode{
		NodeKind:   basetypes.KindMethod,
		Name:       "exec",
		Method:     "exec",
		PkgName:    "*",
		Language:   basetypes.LanguageJava,
		IsResolved: false,
	}.InitToNodeID()
	callEdge := makeEdge("fn_caller", callTarget, basetypes.EdgeCalls)
	callEdge.Meta = map[string]any{basetypes.MetaReceiverType: "Runtime", basetypes.MetaReceiverEvidence: basetypes.ReceiverEvidenceExplicit}
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("fn_caller", basetypes.KindMethod, "caller", "common/VulnParent.java", "common"),
			localExec,
		},
		[]*basetypes.Edge{callEdge},
	)
	r := New(store)
	count := mustResolveAll(t, r)
	if count != 1 {
		t.Fatalf("expected builtin Runtime.exec resolution, got %d", count)
	}
	if findEdge(store, "fn_caller", "method_local_exec", basetypes.EdgeCalls) != nil {
		t.Fatal("receiver-typed Runtime.exec must not use imported wildcard fallback")
	}
	requireRuntimeBuiltinEdge(t, store, graph_testutil.OutEdges(t, context.Background(), store, "fn_caller"), basetypes.LanguageJava)
}
func TestResolveMethodCall_KotlinRuntimePrefersStdlib(t *testing.T) {
	store := newTestStore()
	localExec := &basetypes.Node{
		ID: "method_local_exec", Kind: basetypes.KindMethod, Name: "exec",
		FilePath: "common/VulnParent.kt", PkgName: "common", TypeName: "VulnParent",
	}
	callTarget := basetypes.ToNode{
		NodeKind: basetypes.KindMethod, Name: "exec", Method: "exec",
		Language: basetypes.LanguageKotlin, IsResolved: false,
	}.InitToNodeID()
	callEdge := makeEdge("fn_caller", callTarget, basetypes.EdgeCalls)
	callEdge.Meta = map[string]any{
		basetypes.MetaReceiverType:     "Runtime",
		basetypes.MetaReceiverEvidence: basetypes.ReceiverEvidenceExplicit,
	}
	if err := store.AddBatchContext(context.Background(), []*basetypes.Node{
		makeNode("fn_caller", basetypes.KindMethod, "caller", "common/VulnParent.kt", "common"),
		localExec,
	}, []*basetypes.Edge{callEdge}); err != nil {
		t.Fatal(err)
	}
	if count := mustResolveAll(t, New(store)); count != 1 {
		t.Fatalf("expected Kotlin Runtime.exec resolution, got %d", count)
	}
	if findEdge(store, "fn_caller", localExec.ID, basetypes.EdgeCalls) != nil {
		t.Fatal("Kotlin Runtime.exec must not resolve to local same-name method")
	}
	requireRuntimeBuiltinEdge(t, store, graph_testutil.OutEdges(t, context.Background(), store, "fn_caller"), basetypes.LanguageKotlin)
}
func TestResolveMethodCall_WithReceiverTypeMatchesOwner(t *testing.T) {
	store := newTestStore()
	target := &basetypes.Node{
		ID:       "method_parent_exec",
		Kind:     basetypes.KindMethod,
		Name:     "exec",
		FilePath: "common/VulnParent.java",
		PkgName:  "common",
		TypeName: "VulnParent",
	}
	callTarget := basetypes.ToNode{
		NodeKind:   basetypes.KindMethod,
		Name:       "exec",
		Method:     "exec",
		Language:   basetypes.LanguageJava,
		IsResolved: false,
	}.InitToNodeID()
	callEdge := makeEdge("fn_caller", callTarget, basetypes.EdgeCalls)
	callEdge.Meta = receiverTypeMeta("VulnParent")
	owner := makeNode("type_parent", basetypes.KindType, "VulnParent", "common/VulnParent.java", "common")
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("fn_caller", basetypes.KindMethod, "caller", "common/VulnParent.java", "common"),
			target, owner,
		},
		[]*basetypes.Edge{callEdge},
	)
	r := New(store)
	count := mustResolveAll(t, r)
	if count != 1 {
		t.Fatalf("expected receiver owner resolution, got %d", count)
	}
	if findEdge(store, "fn_caller", "method_parent_exec", basetypes.EdgeCalls) == nil {
		t.Fatal("receiver-typed call should resolve to matching owner method")
	}
}
func TestReceiverCandidateScopeMatchesFailsClosedForIncompleteIdentity(t *testing.T) {
	caller := &basetypes.Node{ID: "caller", PkgName: "demo", ScopeID: "scope-1"}
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}}
	edge := &basetypes.Edge{From: caller.ID, Meta: map[string]any{basetypes.MetaReceiverType: "Worker"}}
	if receiverCandidateScopeMatches(ctx, edge, &basetypes.Node{ID: "candidate", PkgName: "demo"}, "Worker") {
		t.Fatal("candidate without scope must not bypass a complete caller scope")
	}
	caller.ScopeID = ""
	if !receiverCandidateScopeMatches(ctx, edge, &basetypes.Node{ID: "candidate", PkgName: "demo", ScopeID: "scope-2"}, "Worker") {
		t.Fatal("matching package should remain usable when caller scope is unavailable")
	}
	if receiverCandidateScopeMatches(ctx, edge, &basetypes.Node{ID: "candidate", PkgName: "other", ScopeID: "scope-2"}, "Worker") {
		t.Fatal("different package must not pass the package fallback")
	}
}

func TestReceiverCandidateDecisionRecordsExplicitConflicts(t *testing.T) {
	caller := &basetypes.Node{ID: "caller", PkgName: "demo", ScopeID: "scope-1"}
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}}
	edge := &basetypes.Edge{From: caller.ID, To: "unresolved.run", Kind: basetypes.EdgeCalls}
	candidates := []*basetypes.Node{
		{ID: "wrong-receiver", Kind: basetypes.KindMethod, TypeName: "Other", PkgName: "demo", ScopeID: "scope-1"},
		{ID: "wrong-scope", Kind: basetypes.KindMethod, TypeName: "Worker", PkgName: "demo", ScopeID: "scope-2"},
	}
	if candidate, _ := receiverCandidateDecision(ctx, candidates, "Worker", edge); candidate != nil {
		t.Fatalf("candidate = %#v, want nil", candidate)
	}
	exclusions, err := basetypes.DecodeCandidateExclusions(edge.Meta[basetypes.MetaCandidateExclusions])
	if err != nil || len(exclusions) != 2 || exclusions[0].Reason != basetypes.CandidateExclusionReceiverTypeConflict || exclusions[1].Reason != basetypes.CandidateExclusionScopeConflict {
		t.Fatalf("exclusions = %#v, err = %v", exclusions, err)
	}
}
func TestReceiverMatchedCandidateRejectsIdentitylessCandidates(t *testing.T) {
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{
		"caller": {ID: "caller", Kind: basetypes.KindFunction},
	}}
	edge := &basetypes.Edge{From: "caller"}
	unique := &basetypes.Node{ID: "unique", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Worker"}
	if got := receiverMatchedCandidate(ctx, []*basetypes.Node{unique}, "Worker", edge); got != nil {
		t.Fatal("identity-less candidate must not be confirmed")
	}
	other := &basetypes.Node{ID: "other", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Worker"}
	if got := receiverMatchedCandidate(ctx, []*basetypes.Node{unique, other}, "Worker", edge); got != nil {
		t.Fatal("multiple identity-less candidates must not be guessed")
	}
}
func TestScopedTypePathRejectsCrossScopeRelation(t *testing.T) {
	ctx := &ResolverContext{
		nodeByID: map[string]*basetypes.Node{
			"child":  {ID: "child", Kind: basetypes.KindType, Name: "Child", ScopeID: "scope-1"},
			"parent": {ID: "parent", Kind: basetypes.KindType, Name: "Parent", ScopeID: "scope-2"},
		},
		scopedTypeParents: map[string]map[string]struct{}{"child": {"parent": {}}},
	}
	if scopedTypePathContains(ctx, "child", "parent", map[string]bool{}) {
		t.Fatal("cross-scope type relation must not satisfy receiver inheritance")
	}
}
func requireRuntimeBuiltinEdge(t *testing.T, store graph_store.ContextReader, edges []*basetypes.Edge, language string) {
	t.Helper()
	for _, edge := range edges {
		target := persistedTestTarget(t, store, edge)
		if target.NodeKind != basetypes.KindMethod {
			continue
		}
		if target.TypeName == "Runtime" && (target.Method == "exec" || target.Name == "exec") && target.Language == language {
			return
		}
	}
	t.Fatal("expected Runtime.exec builtin edge")
}

// TestResolveMethodCall_WithReceiverTypeMatchesParentMethod verifies receiver-typed calls can resolve to inherited parent methods.
func TestResolveMethodCall_WithReceiverTypeMatchesParentMethod(t *testing.T) {
	store := newTestStore()
	parent := &basetypes.Node{ID: "type_parent", Kind: basetypes.KindType, Name: "VulnParent", FilePath: "common/VulnParent.java"}
	child := &basetypes.Node{ID: "type_child", Kind: basetypes.KindType, Name: "VulnChild", FilePath: "common/VulnChild.java"}
	method := &basetypes.Node{ID: "method_parent_exec", Kind: basetypes.KindMethod, Name: "exec", FilePath: "common/VulnParent.java", TypeName: "VulnParent"}
	callTarget := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "exec", Method: "exec", Language: basetypes.LanguageJava, IsResolved: false}.InitToNodeID()
	callEdge := makeEdge("fn_caller", callTarget, basetypes.EdgeCalls)
	callEdge.Meta = receiverTypeMeta("VulnChild")
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{makeNode("fn_caller", basetypes.KindMethod, "caller", "common/VulnChild.java", "common"), parent, child, method},
		[]*basetypes.Edge{{From: child.ID, To: parent.ID, Kind: basetypes.EdgeExtends}, callEdge},
	)
	r := New(store)
	count := mustResolveAll(t, r)
	if count != 1 {
		t.Fatalf("expected parent method resolution, got %d", count)
	}
	if findEdge(store, "fn_caller", "method_parent_exec", basetypes.EdgeCalls) == nil {
		t.Fatal("child receiver should resolve inherited parent method")
	}
}

// TestResolveMethodCall_ImplicitReceiverMatchesInheritedParentMethod verifies that bare method calls can resolve by the owning type's inheritance chain.
func TestResolveMethodCall_ImplicitReceiverMatchesInheritedParentMethod(t *testing.T) {
	store := newTestStore()
	parent := &basetypes.Node{ID: "type_parent", Kind: basetypes.KindType, Name: "VulnParent", FilePath: "common/VulnParent.java", PkgName: "common"}
	child := &basetypes.Node{ID: "type_child", Kind: basetypes.KindType, Name: "InterfaceImpl", FilePath: "cmd_exec/InterfaceImpl.java", PkgName: "cmd_exec"}
	caller := &basetypes.Node{ID: "method_run", Kind: basetypes.KindMethod, Name: "run", FilePath: "cmd_exec/InterfaceImpl.java", PkgName: "cmd_exec", TypeName: "InterfaceImpl"}
	target := &basetypes.Node{ID: "method_parent_exec", Kind: basetypes.KindMethod, Name: "exec", FilePath: "common/VulnParent.java", PkgName: "common", TypeName: "VulnParent"}
	callTarget := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "exec", Method: "exec", Language: basetypes.LanguageJava, IsResolved: false}.InitToNodeID()
	callEdge := makeEdge(caller.ID, callTarget, basetypes.EdgeCalls)
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{parent, child, caller, target},
		[]*basetypes.Edge{
			{From: child.ID, To: parent.ID, Kind: basetypes.EdgeExtends},
			callEdge,
		},
	)
	count := mustResolveAll(t, New(store))
	if count != 1 {
		t.Fatalf("expected implicit receiver resolution, got %d", count)
	}
	resolved := findEdge(store, caller.ID, target.ID, basetypes.EdgeCalls)
	if resolved == nil {
		t.Fatal("implicit receiver call should resolve to inherited parent method")
	}
	if resolved.Origin != basetypes.OriginASTResolved {
		t.Fatalf("expected ast_resolved origin, got %s", resolved.Origin)
	}
}

// TestResolveMethodCall_ImplicitReceiverMatchesQualifiedExtendsTarget verifies that qualified unresolved type targets can participate in inheritance resolution.
func TestResolveMethodCall_ImplicitReceiverMatchesQualifiedExtendsTarget(t *testing.T) {
	store := newTestStore()
	child := &basetypes.Node{ID: "type_child", Kind: basetypes.KindType, Name: "InterfaceImpl", FilePath: "cmd_exec/InterfaceImpl.java", PkgName: "cmd_exec"}
	mid := &basetypes.Node{ID: "type_mid", Kind: basetypes.KindType, Name: "VulnChild", FilePath: "common/VulnChild.java", PkgName: "common"}
	parent := &basetypes.Node{ID: "type_parent", Kind: basetypes.KindType, Name: "VulnParent", FilePath: "common/VulnParent.java", PkgName: "common"}
	caller := &basetypes.Node{ID: "method_run", Kind: basetypes.KindMethod, Name: "run", FilePath: "cmd_exec/InterfaceImpl.java", PkgName: "cmd_exec", TypeName: "InterfaceImpl"}
	target := &basetypes.Node{ID: "method_parent_exec", Kind: basetypes.KindMethod, Name: "exec", FilePath: "common/VulnParent.java", PkgName: "common", TypeName: "VulnParent"}
	callTarget := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "exec", Method: "exec", Language: basetypes.LanguageJava, IsResolved: false}.InitToNodeID()
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{child, mid, parent, caller, target},
		[]*basetypes.Edge{
			{From: child.ID, To: mid.ID, Kind: basetypes.EdgeExtends},
			{From: mid.ID, To: parent.ID, Kind: basetypes.EdgeExtends},
			makeEdge(caller.ID, callTarget, basetypes.EdgeCalls),
		},
	)
	count := mustResolveAll(t, New(store))
	if count != 1 {
		t.Fatalf("expected qualified extends implicit receiver resolution, got %d", count)
	}
	if findEdge(store, caller.ID, target.ID, basetypes.EdgeCalls) == nil {
		t.Fatal("qualified extends target should resolve inherited method")
	}
}

// TestResolveMethodCall_ImplicitReceiverUsesMemberOfOwner verifies that when TypeName is missing, the owning type can be found via member_of.
func TestResolveMethodCall_ImplicitReceiverUsesMemberOfOwner(t *testing.T) {
	store := newTestStore()
	owner := &basetypes.Node{ID: "type_impl", Kind: basetypes.KindType, Name: "InterfaceImpl", FilePath: "cmd_exec/InterfaceImpl.cpp", PkgName: "cmd_exec"}
	target := &basetypes.Node{ID: "method_exec", Kind: basetypes.KindMethod, Name: "exec", FilePath: "cmd_exec/InterfaceImpl.cpp", PkgName: "cmd_exec", TypeName: "InterfaceImpl"}
	caller := &basetypes.Node{ID: "method_run", Kind: basetypes.KindMethod, Name: "run", FilePath: "cmd_exec/InterfaceImpl.cpp", PkgName: "cmd_exec"}
	callTarget := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "exec", Method: "exec", Language: basetypes.LanguageCpp, IsResolved: false}.InitToNodeID()
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{owner, target, caller},
		[]*basetypes.Edge{
			{From: caller.ID, To: owner.ID, Kind: basetypes.EdgeMemberOf},
			makeEdge(caller.ID, callTarget, basetypes.EdgeCalls),
		},
	)
	ctx := mustBuildResolverContext(t, t.Context(), store)
	if got := New(store).implicitReceiverType(ctx, makeEdge(caller.ID, callTarget, basetypes.EdgeCalls)); got != owner.Name {
		t.Fatalf("member_of implicit receiver = %q, want %q", got, owner.Name)
	}
}

// TestResolveMethodCall_ImplicitReceiverPromotesTextMatchedEdge verifies that a bound weak call edge can be proven and promoted by an implicit receiver.
func TestResolveMethodCall_ImplicitReceiverPromotesTextMatchedEdge(t *testing.T) {
	store := newTestStore()
	parent := &basetypes.Node{ID: "type_parent", Kind: basetypes.KindType, Name: "VulnParent", FilePath: "common/VulnParent.cpp", PkgName: "common", Language: basetypes.LanguageCpp}
	child := &basetypes.Node{ID: "type_child", Kind: basetypes.KindType, Name: "InterfaceImpl", FilePath: "cmd_exec/InterfaceImpl.cpp", PkgName: "cmd_exec", Language: basetypes.LanguageCpp}
	caller := &basetypes.Node{ID: "method_run", Kind: basetypes.KindMethod, Name: "run", FilePath: "cmd_exec/InterfaceImpl.cpp", PkgName: "cmd_exec", TypeName: "InterfaceImpl", Language: basetypes.LanguageCpp}
	target := &basetypes.Node{ID: "method_parent_exec", Kind: basetypes.KindMethod, Name: "exec", FilePath: "common/VulnParent.cpp", PkgName: "common", TypeName: "VulnParent", Language: basetypes.LanguageCpp}
	callEdge := makeEdge(caller.ID, target.ID, basetypes.EdgeCalls)
	callEdge.Origin = basetypes.OriginTextMatched
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{parent, child, caller, target},
		[]*basetypes.Edge{
			{From: child.ID, To: parent.ID, Kind: basetypes.EdgeExtends},
			callEdge,
		},
	)
	count := mustResolveAll(t, New(store))
	if count != 1 {
		t.Fatalf("expected text matched call promotion, got %d", count)
	}
	resolved := findEdge(store, caller.ID, target.ID, basetypes.EdgeCalls)
	if resolved == nil {
		t.Fatal("promoted call edge should remain on the inherited parent method")
	}
	if resolved.Origin != basetypes.OriginASTResolved {
		t.Fatalf("expected ast_resolved origin, got %s", resolved.Origin)
	}
}

// TestResolveMethodCall_ReceiverVariableConstructorMatchesInheritedMethod verifies that a variable receiver can have its type inferred from a constructor call.
func TestResolveMethodCall_ReceiverVariableConstructorMatchesInheritedMethod(t *testing.T) {
	store := newTestStore()
	parent := &basetypes.Node{ID: "type_parent", Kind: basetypes.KindType, Name: "VulnParent", FilePath: "common/VulnParent.js", PkgName: "common"}
	childType := &basetypes.Node{ID: "type_child", Kind: basetypes.KindType, Name: "VulnChild", FilePath: "common/VulnChild.js", PkgName: "common"}
	caller := &basetypes.Node{ID: "method_run_child", Kind: basetypes.KindMethod, Name: "runByChild", FilePath: "FuncCall.js", PkgName: "", TypeName: "FuncCall"}
	local := &basetypes.Node{ID: "local_child", Kind: basetypes.KindLocal, Name: "child", FilePath: "FuncCall.js", StartLine: 6}
	target := &basetypes.Node{ID: "method_parent_exec", Kind: basetypes.KindMethod, Name: "exec", FilePath: "common/VulnParent.js", PkgName: "common", TypeName: "VulnParent"}
	callTarget := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "exec", Method: "exec", Language: basetypes.LanguageJavaScript, IsResolved: false}.InitToNodeID()
	callEdge := makeEdge(caller.ID, callTarget, basetypes.EdgeCalls)
	callEdge.SourceFile = "FuncCall.js"
	callEdge.Line = 7
	callEdge.Meta = map[string]any{basetypes.MetaReceiver: "child"}
	ctorEdge := makeEdge(caller.ID, childType.ID, basetypes.EdgeCalls)
	ctorEdge.SourceFile = "FuncCall.js"
	ctorEdge.Line = 6
	ctorEdge.Meta = map[string]any{basetypes.MetaIsConstructor: true}
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{parent, childType, caller, local, target},
		[]*basetypes.Edge{
			{From: childType.ID, To: parent.ID, Kind: basetypes.EdgeExtends},
			{From: local.ID, To: caller.ID, Kind: basetypes.EdgeMemberOf, SourceFile: "FuncCall.js", Line: 6},
			ctorEdge,
			callEdge,
		},
	)
	count := mustResolveAll(t, New(store))
	if count != 1 {
		t.Fatalf("expected receiver variable constructor resolution, got %d", count)
	}
	if findEdge(store, caller.ID, target.ID, basetypes.EdgeCalls) == nil {
		t.Fatal("receiver variable should resolve to inherited parent method")
	}
}

// TestResolveMethodCall_ReceiverVariableInstantiationMatchesInheritedMethod verifies that instantiates can infer receiver type.
func TestResolveMethodCall_ReceiverVariableInstantiationMatchesInheritedMethod(t *testing.T) {
	store := newTestStore()
	parent := &basetypes.Node{ID: "type_parent", Kind: basetypes.KindType, Name: "VulnParent", FilePath: "common/VulnParent.ts", PkgName: "common"}
	childType := &basetypes.Node{ID: "type_child", Kind: basetypes.KindType, Name: "VulnChild", FilePath: "common/VulnChild.ts", PkgName: "common"}
	caller := &basetypes.Node{ID: "method_run_child", Kind: basetypes.KindMethod, Name: "runByChild", FilePath: "FuncCall.ts", TypeName: "FuncCall"}
	local := &basetypes.Node{ID: "local_child", Kind: basetypes.KindLocal, Name: "child", FilePath: "FuncCall.ts", StartLine: 7}
	target := &basetypes.Node{ID: "method_parent_exec", Kind: basetypes.KindMethod, Name: "exec", FilePath: "common/VulnParent.ts", PkgName: "common", TypeName: "VulnParent"}
	callTarget := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "exec", Method: "exec", Language: basetypes.LanguageTypeScript, IsResolved: false}.InitToNodeID()
	callEdge := makeEdge(caller.ID, callTarget, basetypes.EdgeCalls)
	callEdge.SourceFile = "FuncCall.ts"
	callEdge.Line = 8
	callEdge.Meta = map[string]any{basetypes.MetaReceiver: "child"}
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{parent, childType, caller, local, target},
		[]*basetypes.Edge{
			{From: childType.ID, To: parent.ID, Kind: basetypes.EdgeExtends},
			{From: local.ID, To: caller.ID, Kind: basetypes.EdgeMemberOf, SourceFile: "FuncCall.ts", Line: 7},
			{From: caller.ID, To: childType.ID, Kind: basetypes.EdgeInstantiates, SourceFile: "FuncCall.ts", Line: 7},
			callEdge,
		},
	)
	count := mustResolveAll(t, New(store))
	if count != 1 {
		t.Fatalf("expected receiver variable instantiation resolution, got %d", count)
	}
	if findEdge(store, caller.ID, target.ID, basetypes.EdgeCalls) == nil {
		t.Fatal("instantiated receiver variable should resolve inherited method")
	}
}

// TestResolveMethodCall_ReceiverVariableKeepsCandidateEvidence verifies that incomplete identity does not confirm a weak call edge.
func TestResolveMethodCall_ReceiverVariableKeepsCandidateEvidence(t *testing.T) {
	store := newTestStore()
	caller := &basetypes.Node{ID: "method_run_iface", Kind: basetypes.KindMethod, Name: "runByInterface", FilePath: "FuncCall.js", TypeName: "FuncCall"}
	local := &basetypes.Node{ID: "local_runner", Kind: basetypes.KindLocal, Name: "runner", FilePath: "FuncCall.js", StartLine: 11}
	implType := &basetypes.Node{ID: "type_impl", Kind: basetypes.KindType, Name: "InterfaceImpl", FilePath: "cmd_exec/InterfaceImpl.js", PkgName: "cmd_exec"}
	target := &basetypes.Node{ID: "method_run", Kind: basetypes.KindMethod, Name: "run", FilePath: "cmd_exec/InterfaceImpl.js", PkgName: "cmd_exec", TypeName: "InterfaceImpl"}
	callEdge := makeEdge(caller.ID, target.ID, basetypes.EdgeCalls)
	callEdge.SourceFile = "FuncCall.js"
	callEdge.Line = 12
	callEdge.Origin = basetypes.OriginTextMatched
	callEdge.Meta = map[string]any{basetypes.MetaReceiver: "runner"}
	ctorEdge := makeEdge(caller.ID, implType.ID, basetypes.EdgeCalls)
	ctorEdge.SourceFile = "FuncCall.js"
	ctorEdge.Line = 11
	ctorEdge.Meta = map[string]any{basetypes.MetaIsConstructor: true}
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{caller, local, implType, target},
		[]*basetypes.Edge{
			{From: local.ID, To: caller.ID, Kind: basetypes.EdgeMemberOf, SourceFile: "FuncCall.js", Line: 11},
			ctorEdge,
			callEdge,
		},
	)
	count := mustResolveAll(t, New(store))
	if count != 0 {
		t.Fatalf("weak receiver evidence should not materialize an edge, got %d", count)
	}
	resolved := findEdge(store, caller.ID, target.ID, basetypes.EdgeCalls)
	if resolved == nil || resolved.To != target.ID {
		t.Fatal("weak receiver edge should keep its original target boundary")
	}
}

// TestResolveMethodCall_WithReceiverTypeDoesNotMatchUnrelatedParent verifies that an unrelated receiver does not match a local parent method.
func TestResolveMethodCall_WithReceiverTypeDoesNotMatchUnrelatedParent(t *testing.T) {
	store := newTestStore()
	method := &basetypes.Node{ID: "method_parent_exec", Kind: basetypes.KindMethod, Name: "exec", FilePath: "common/VulnParent.java", TypeName: "VulnParent"}
	callTarget := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "exec", Method: "exec", Language: basetypes.LanguageJava, IsResolved: false}.InitToNodeID()
	callEdge := makeEdge("fn_caller", callTarget, basetypes.EdgeCalls)
	callEdge.Meta = map[string]any{basetypes.MetaReceiverType: "Runtime", basetypes.MetaReceiverEvidence: basetypes.ReceiverEvidenceExplicit}
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{makeNode("fn_caller", basetypes.KindMethod, "caller", "common/VulnChild.java", "common"), method},
		[]*basetypes.Edge{callEdge},
	)
	r := New(store)
	count := mustResolveAll(t, r)
	if count != 1 {
		t.Fatalf("expected Runtime builtin resolution, got %d", count)
	}
	if findEdge(store, "fn_caller", "method_parent_exec", basetypes.EdgeCalls) != nil {
		t.Fatal("unrelated receiver must not resolve to local parent method")
	}
	requireRuntimeBuiltinEdge(t, store, graph_testutil.OutEdges(t, context.Background(), store, "fn_caller"), basetypes.LanguageJava)
}

// TestResolveMethodCall_WithReceiverTypeKeepsBoundaryInsteadOfTextMatch verifies that an unknown receiver remains unresolved.
func TestResolveMethodCall_WithReceiverTypeKeepsBoundaryInsteadOfTextMatch(t *testing.T) {
	store := newTestStore()
	localRun := &basetypes.Node{
		ID:       "method_local_run",
		Kind:     basetypes.KindMethod,
		Name:     "run",
		FilePath: "cmd_exec/InterfaceImpl.java",
		PkgName:  "testdata.java.cmd_exec",
		TypeName: "InterfaceImpl",
	}
	callTarget := basetypes.ToNode{
		NodeKind:   basetypes.KindMethod,
		Name:       "run",
		Method:     "run",
		PkgName:    "*",
		Language:   basetypes.LanguageJava,
		IsResolved: false,
	}.InitToNodeID()
	callEdge := makeEdge("fn_main", callTarget, basetypes.EdgeCalls)
	callEdge.Meta = map[string]any{
		basetypes.MetaReceiverType:     "SpringApplication",
		basetypes.MetaReceiverEvidence: basetypes.ReceiverEvidenceNone,
	}
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("fn_main", basetypes.KindMethod, "main", "Application.java", "testdata.java"),
			localRun,
		},
		[]*basetypes.Edge{callEdge},
	)
	r := New(store)
	count := mustResolveAll(t, r)
	if count == 0 {
		t.Fatal("expected unresolved receiver evidence to be recorded")
	}
	if findEdge(store, "fn_main", "method_local_run", basetypes.EdgeCalls) != nil {
		t.Fatal("SpringApplication.run must not text-match to local InterfaceImpl.run")
	}
	edges := graph_testutil.OutEdges(t, context.Background(), store, "fn_main")
	if len(edges) != 1 {
		t.Fatalf("expected one unresolved call edge, got %d", len(edges))
	}
	target := basetypes.ToNodeFromID(edges[0].To)
	if target.IsResolved {
		t.Fatal("unknown receiver must remain a canonical unresolved target")
	}
	if !basetypes.IsCanonicalUnresolvedTarget(edges[0].To) {
		t.Fatalf("target is not canonical unresolved: %s", edges[0].To)
	}
}
func TestResolveMethodCall_StrongReceiverRejectsOwnerlessNameAncestry(t *testing.T) {
	store := newTestStore()
	caller := makeNode("fn_ownerless", basetypes.KindMethod, "caller", "main.go", "app")
	child := makeNode("type_child", basetypes.KindType, "Child", "main.go", "app")
	method := &basetypes.Node{
		ID: "method_run_parent", Kind: basetypes.KindMethod, Name: "run",
		FilePath: "base.go", PkgName: "app", TypeName: "Parent",
	}
	target := basetypes.ToNode{
		NodeKind: basetypes.KindMethod, Name: "run", Method: "run",
		Language: basetypes.LanguageGo, IsResolved: false,
	}.InitToNodeID()
	call := makeEdge(caller.ID, target, basetypes.EdgeCalls)
	call.Meta = map[string]any{
		basetypes.MetaReceiverType:     "Child",
		basetypes.MetaReceiverEvidence: basetypes.ReceiverEvidenceExplicit,
	}
	if err := store.AddBatchContext(context.Background(),
		[]*basetypes.Node{caller, child, method},
		[]*basetypes.Edge{
			{From: child.ID, To: "type_parent", Kind: basetypes.EdgeExtends},
			call,
		}); err != nil {
		t.Fatal(err)
	}
	_ = mustResolveAll(t, New(store))
	if resolved := findEdge(store, caller.ID, method.ID, basetypes.EdgeCalls); resolved != nil {
		t.Fatal("strong receiver must reject a candidate without a real method owner relation")
	}
}
