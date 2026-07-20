package resolver

import (
	"testing"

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
	}.ToNodeID()
	callEdge := makeEdge("fn_caller", callTarget, basetypes.EdgeCalls)
	callEdge.Meta = map[string]any{basetypes.MetaReceiverType: "Runtime"}

	store.AddBatch(
		[]*basetypes.Node{
			makeNode("fn_caller", basetypes.KindMethod, "caller", "common/VulnParent.java", "common"),
			localExec,
		},
		[]*basetypes.Edge{callEdge},
	)

	r := New(store)
	count := r.ResolveAll()
	if count != 1 {
		t.Fatalf("expected builtin Runtime.exec resolution, got %d", count)
	}
	if findEdge(store, "fn_caller", "method_local_exec", basetypes.EdgeCalls) != nil {
		t.Fatal("receiver-typed Runtime.exec must not resolve to local VulnParent.exec")
	}
	requireRuntimeBuiltinEdge(t, store.GetOutEdges("fn_caller"), basetypes.LanguageJava)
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
	}.ToNodeID()
	callEdge := makeEdge("fn_caller", callTarget, basetypes.EdgeCalls)
	callEdge.Meta = map[string]any{basetypes.MetaReceiverType: "Runtime"}

	store.AddBatch(
		[]*basetypes.Node{
			makeNode("fn_caller", basetypes.KindMethod, "caller", "common/VulnParent.java", "common"),
			localExec,
		},
		[]*basetypes.Edge{callEdge},
	)

	r := New(store)
	count := r.ResolveAll()
	if count != 1 {
		t.Fatalf("expected builtin Runtime.exec resolution, got %d", count)
	}
	if findEdge(store, "fn_caller", "method_local_exec", basetypes.EdgeCalls) != nil {
		t.Fatal("receiver-typed Runtime.exec must not use imported wildcard fallback")
	}
	requireRuntimeBuiltinEdge(t, store.GetOutEdges("fn_caller"), basetypes.LanguageJava)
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
	}.ToNodeID()
	callEdge := makeEdge("fn_caller", callTarget, basetypes.EdgeCalls)
	callEdge.Meta = map[string]any{basetypes.MetaReceiverType: "VulnParent"}

	store.AddBatch(
		[]*basetypes.Node{
			makeNode("fn_caller", basetypes.KindMethod, "caller", "common/VulnParent.java", "common"),
			target,
		},
		[]*basetypes.Edge{callEdge},
	)

	r := New(store)
	count := r.ResolveAll()
	if count != 1 {
		t.Fatalf("expected receiver owner resolution, got %d", count)
	}
	if findEdge(store, "fn_caller", "method_parent_exec", basetypes.EdgeCalls) == nil {
		t.Fatal("receiver-typed call should resolve to matching owner method")
	}
}

func requireRuntimeBuiltinEdge(t *testing.T, edges []*basetypes.Edge, language string) {
	t.Helper()
	for _, edge := range edges {
		target := basetypes.ParseUnifiedNodeID(edge.To)
		if target.NodeKind != basetypes.KindBuiltin {
			continue
		}
		if target.TypeName == "Runtime" && target.Method == "exec" && target.Language == language {
			return
		}
	}
	t.Fatal("expected Runtime.exec builtin edge")
}

// TestResolveMethodCall_WithReceiverTypeMatchesParentMethod ???? receiver ????????
func TestResolveMethodCall_WithReceiverTypeMatchesParentMethod(t *testing.T) {
	store := newTestStore()
	parent := &basetypes.Node{ID: "type_parent", Kind: basetypes.KindType, Name: "VulnParent", FilePath: "common/VulnParent.java"}
	child := &basetypes.Node{ID: "type_child", Kind: basetypes.KindType, Name: "VulnChild", FilePath: "common/VulnChild.java"}
	method := &basetypes.Node{ID: "method_parent_exec", Kind: basetypes.KindMethod, Name: "exec", FilePath: "common/VulnParent.java", TypeName: "VulnParent"}
	callTarget := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "exec", Method: "exec", Language: basetypes.LanguageJava, IsResolved: false}.ToNodeID()
	callEdge := makeEdge("fn_caller", callTarget, basetypes.EdgeCalls)
	callEdge.Meta = map[string]any{basetypes.MetaReceiverType: "VulnChild"}

	store.AddBatch(
		[]*basetypes.Node{makeNode("fn_caller", basetypes.KindMethod, "caller", "common/VulnChild.java", "common"), parent, child, method},
		[]*basetypes.Edge{{From: child.ID, To: parent.ID, Kind: basetypes.EdgeExtends}, callEdge},
	)

	r := New(store)
	count := r.ResolveAll()
	if count != 1 {
		t.Fatalf("expected parent method resolution, got %d", count)
	}
	if findEdge(store, "fn_caller", "method_parent_exec", basetypes.EdgeCalls) == nil {
		t.Fatal("child receiver should resolve inherited parent method")
	}
}

// TestResolveMethodCall_WithReceiverTypeDoesNotMatchUnrelatedParent ???? receiver ???????????
func TestResolveMethodCall_WithReceiverTypeDoesNotMatchUnrelatedParent(t *testing.T) {
	store := newTestStore()
	method := &basetypes.Node{ID: "method_parent_exec", Kind: basetypes.KindMethod, Name: "exec", FilePath: "common/VulnParent.java", TypeName: "VulnParent"}
	callTarget := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "exec", Method: "exec", Language: basetypes.LanguageJava, IsResolved: false}.ToNodeID()
	callEdge := makeEdge("fn_caller", callTarget, basetypes.EdgeCalls)
	callEdge.Meta = map[string]any{basetypes.MetaReceiverType: "Runtime"}

	store.AddBatch(
		[]*basetypes.Node{makeNode("fn_caller", basetypes.KindMethod, "caller", "common/VulnChild.java", "common"), method},
		[]*basetypes.Edge{callEdge},
	)

	r := New(store)
	count := r.ResolveAll()
	if count != 1 {
		t.Fatalf("expected Runtime builtin resolution, got %d", count)
	}
	if findEdge(store, "fn_caller", "method_parent_exec", basetypes.EdgeCalls) != nil {
		t.Fatal("unrelated receiver must not resolve to local parent method")
	}
	requireRuntimeBuiltinEdge(t, store.GetOutEdges("fn_caller"), basetypes.LanguageJava)
}

// TestResolveMethodCall_WithReceiverTypeSynthesizesExternalInsteadOfTextMatch 验证未知接收者不会文本匹配到本地同名方法。
func TestResolveMethodCall_WithReceiverTypeSynthesizesExternalInsteadOfTextMatch(t *testing.T) {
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
	}.ToNodeID()
	callEdge := makeEdge("fn_main", callTarget, basetypes.EdgeCalls)
	callEdge.Meta = map[string]any{basetypes.MetaReceiverType: "SpringApplication"}

	store.AddBatch(
		[]*basetypes.Node{
			makeNode("fn_main", basetypes.KindMethod, "main", "Application.java", "testdata.java"),
			localRun,
		},
		[]*basetypes.Edge{callEdge},
	)

	r := New(store)
	count := r.ResolveAll()
	if count == 0 {
		t.Fatal("expected synthetic receiver resolution")
	}
	if findEdge(store, "fn_main", "method_local_run", basetypes.EdgeCalls) != nil {
		t.Fatal("SpringApplication.run must not text-match to local InterfaceImpl.run")
	}
	for _, edge := range store.GetOutEdges("fn_main") {
		target := basetypes.ParseUnifiedNodeID(edge.To)
		if target.TypeName == "SpringApplication" && target.Method == "run" {
			return
		}
	}
	t.Fatal("expected synthetic SpringApplication.run edge")
}
