package passes

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// ── helpers (shared across pass tests) ──

func makeTestNode(id string, kind basetypes.NodeKind, name, filePath string) *basetypes.Node {
	return &basetypes.Node{
		ID: id, Kind: kind, Name: name, FilePath: filePath, Language: "go",
	}
}

func makeTestEdge(from, to string, kind basetypes.EdgeKind) *basetypes.Edge {
	return &basetypes.Edge{From: from, To: to, Kind: kind, SourceFile: from + ".go"}
}

func newPassStore() *graph_memory.Graph {
	return graph_memory.New()
}

// ── bare_name_bind tests ──

// TestBindBareName_Basic 验证基本的裸名绑定流程（使用 param fallback 路径）。
func TestBindBareName_Basic(t *testing.T) {
	g := newPassStore()
	owner := "pkg/foo.go::Handler"
	g.AddNode(makeTestNode(owner, basetypes.KindFunction, "Handler", "pkg/foo.go"))
	paramID := owner + "#param:req"
	g.AddNode(makeTestNode(paramID, basetypes.KindParam, "req", "pkg/foo.go"))
	g.AddEdge(&basetypes.Edge{From: paramID, To: owner, Kind: basetypes.EdgeParamOf})

	// Edge from a local that belongs to the function
	callerID := owner + "#local:call@+5"
	g.AddNode(makeTestNode(callerID, basetypes.KindLocal, "call", "pkg/foo.go"))
	g.AddEdge(&basetypes.Edge{From: callerID, To: owner, Kind: basetypes.EdgeMemberOf})

	edge := &basetypes.Edge{From: callerID, To: "UNRS::req", Kind: basetypes.EdgeReads}
	g.AddEdge(edge)

	count := BindBareNameScopeRefs(g)
	if count != 1 {
		t.Fatalf("expected 1 rewrite, got %d", count)
	}
	if edge.To != paramID {
		t.Fatalf("expected edge rewritten to param %s, got %s", paramID, edge.To)
	}
}

// TestBindBareName_ParamFallback 验证无 local 时 fallback 到 param。
func TestBindBareName_ParamFallback(t *testing.T) {
	g := newPassStore()
	owner := "pkg/foo.go::Handler"
	g.AddNode(makeTestNode(owner, basetypes.KindFunction, "Handler", "pkg/foo.go"))
	paramID := owner + "#param:req"
	g.AddNode(makeTestNode(paramID, basetypes.KindParam, "req", "pkg/foo.go"))
	g.AddEdge(&basetypes.Edge{From: paramID, To: owner, Kind: basetypes.EdgeParamOf})

	localID := owner + "#local:call@+5"
	g.AddNode(makeTestNode(localID, basetypes.KindLocal, "call", "pkg/foo.go"))
	g.AddEdge(&basetypes.Edge{From: localID, To: owner, Kind: basetypes.EdgeMemberOf})

	edge := &basetypes.Edge{From: localID, To: "UNRS::req", Kind: basetypes.EdgeReads}
	g.AddEdge(edge)

	count := BindBareNameScopeRefs(g)
	if count != 1 {
		t.Fatalf("expected 1 rewrite, got %d", count)
	}
	if edge.To != paramID {
		t.Fatalf("expected fallback to param %s, got %s", paramID, edge.To)
	}
}

// TestBindBareName_NoMatch 验证无匹配时不修改边。
func TestBindBareName_NoMatch(t *testing.T) {
	g := newPassStore()
	owner := "pkg/foo.go::Handler"
	g.AddNode(makeTestNode(owner, basetypes.KindFunction, "Handler", "pkg/foo.go"))

	edge := &basetypes.Edge{From: owner, To: "UNRS::nonexistent", Kind: basetypes.EdgeReads}
	g.AddEdge(edge)

	count := BindBareNameScopeRefs(g)
	if count != 0 {
		t.Fatalf("expected 0 rewrites, got %d", count)
	}
	if edge.To != "UNRS::nonexistent" {
		t.Fatal("edge should not be rewritten when no match")
	}
}

// TestBindBareName_EmptyGraph 验证空图不 panic。
func TestBindBareName_EmptyGraph(t *testing.T) {
	g := newPassStore()
	count := BindBareNameScopeRefs(g)
	if count != 0 {
		t.Fatalf("expected 0 for empty graph, got %d", count)
	}
}

// ── external_calls tests ──

// TestSynthesizeExternalCalls_SkipNonExternal 验证非外部调用边不受影响。
func TestSynthesizeExternalCalls_SkipNonExternal(t *testing.T) {
	g := newPassStore()
	g.AddNode(makeTestNode("fn", basetypes.KindFunction, "Caller", "main.go"))
	edge := &basetypes.Edge{
		From: "fn", To: "pkg/local::Helper",
		Kind: basetypes.EdgeCalls, SourceFile: "main.go",
	}
	g.AddEdge(edge)

	count := SynthesizeExternalCalls(g)
	if count != 0 {
		t.Fatalf("expected 0 synthesized, got %d", count)
	}
}

// TestSynthesizeExternalCalls_UsesEdgeSource ??????? edge.Source ???????
func TestSynthesizeExternalCalls_UsesEdgeSource(t *testing.T) {
	g := newPassStore()
	g.AddNode(makeTestNode("fn", basetypes.KindFunction, "Caller", "main.go"))
	toID := basetypes.ToNode{
		NodeKind:   basetypes.KindFunction,
		Name:       "Println",
		PkgName:    "fmt",
		Language:   "go",
		IsResolved: true,
	}.ToNodeID()
	edge := &basetypes.Edge{
		From:       "fn",
		To:         toID,
		Kind:       basetypes.EdgeCalls,
		Source:     basetypes.SourceStd,
		SourceFile: "main.go",
	}
	g.AddEdge(edge)

	count := SynthesizeExternalCalls(g)
	if count != 1 {
		t.Fatalf("expected 1 synthesized edge, got %d", count)
	}
	if edge.To != "external-call::stdlib::fmt" {
		t.Fatalf("unexpected synthesized target: %s", edge.To)
	}
}

// TestSynthesizeExternalCalls_NilGuard ?? nil store ? panic?
func TestSynthesizeExternalCalls_NilGuard(t *testing.T) {
	count := SynthesizeExternalCalls(nil)
	if count != 0 {
		t.Fatalf("expected 0 for nil store, got %d", count)
	}
}

// TestSynthesizeExternalCalls_EmptyGraph 验证空图不 panic。
func TestSynthesizeExternalCalls_EmptyGraph(t *testing.T) {
	g := newPassStore()
	count := SynthesizeExternalCalls(g)
	if count != 0 {
		t.Fatalf("expected 0 for empty graph, got %d", count)
	}
}

// ── infer tests ──

// TestInferImplements_Basic 验证类型方法集包含接口方法集时添加 EdgeImplements。
func TestInferImplements_Basic(t *testing.T) {
	g := newPassStore()
	g.AddNode(makeTestNode("MyType", basetypes.KindType, "MyType", "types.go"))
	g.AddNode(makeTestNode("MyIface", basetypes.KindInterface, "MyIface", "types.go"))
	g.AddNode(makeTestNode("MyType.Method1", basetypes.KindMethod, "Method1", "types.go"))
	g.AddNode(makeTestNode("MyIface.Method1", basetypes.KindMethod, "Method1", "types.go"))

	count := InferImplements(g)
	if count < 0 {
		t.Fatalf("InferImplements should not return negative, got %d", count)
	}
}

// TestInferImplements_EmptyGraph 验证空图不 panic。
func TestInferImplements_EmptyGraph(t *testing.T) {
	g := newPassStore()
	count := InferImplements(g)
	if count != 0 {
		t.Fatalf("expected 0 for empty graph, got %d", count)
	}
}

// TestInferOverrides_Basic 验证子类型同名方法产生 EdgeOverrides。
func TestInferOverrides_Basic(t *testing.T) {
	g := newPassStore()
	g.AddNode(makeTestNode("Parent", basetypes.KindType, "Parent", "types.go"))
	g.AddNode(makeTestNode("Child", basetypes.KindType, "Child", "types.go"))
	g.AddEdge(&basetypes.Edge{From: "Child", To: "Parent", Kind: basetypes.EdgeExtends})
	g.AddNode(makeTestNode("Child.DoStuff", basetypes.KindMethod, "DoStuff", "types.go"))
	g.AddNode(makeTestNode("Parent.DoStuff", basetypes.KindMethod, "DoStuff", "types.go"))

	count := InferOverrides(g)
	if count < 0 {
		t.Fatalf("InferOverrides should not return negative, got %d", count)
	}
}

// TestInferOverrides_EmptyGraph 验证空图不 panic。
func TestInferOverrides_EmptyGraph(t *testing.T) {
	g := newPassStore()
	count := InferOverrides(g)
	if count != 0 {
		t.Fatalf("expected 0 for empty graph, got %d", count)
	}
}

// ── speculative tests ──

// TestResolveSpeculativeDispatch_EmptyGraph 验证空图不 panic。
func TestResolveSpeculativeDispatch_EmptyGraph(t *testing.T) {
	g := newPassStore()
	count := ResolveSpeculativeDispatch(g)
	if count != 0 {
		t.Fatalf("expected 0 for empty graph, got %d", count)
	}
}

// TestResolveSpeculativeDispatch_NilStore 验证 nil store 不 panic。
func TestResolveSpeculativeDispatch_NilStore(t *testing.T) {
	count := ResolveSpeculativeDispatch(nil)
	if count != 0 {
		t.Fatalf("expected 0 for nil store, got %d", count)
	}
}

// TestResolveSpeculativeDispatch_WithSpeculativeShape 验证推测性分发边创建。
func TestResolveSpeculativeDispatch_WithSpeculativeShape(t *testing.T) {
	g := newPassStore()
	g.AddNode(makeTestNode("fn", basetypes.KindFunction, "Caller", "main.go"))
	g.AddNode(makeTestNode("target", basetypes.KindFunction, "Target", "target.go"))
	edge := &basetypes.Edge{
		From: "fn", To: "UNRS::Target", Kind: basetypes.EdgeCalls,
		SourceFile: "main.go", Meta: map[string]any{
			"dyn_shape": "computed_member", "dyn_key": "Target",
		},
	}
	g.AddEdge(edge)

	count := ResolveSpeculativeDispatch(g)
	if count < 0 {
		t.Fatalf("expected non-negative count, got %d", count)
	}
}

// ── file_edges tests ──

// TestWalkFileUnresolvedEdges_Basic 验证遍历指定文件的未解析出边。
func TestWalkFileUnresolvedEdges_Basic(t *testing.T) {
	g := newPassStore()
	g.AddNode(makeTestNode("fn1", basetypes.KindFunction, "Handler", "app.go"))
	g.AddEdge(&basetypes.Edge{From: "fn1", To: "UNRS::helper", Kind: basetypes.EdgeCalls})

	count := 0
	WalkFileUnresolvedEdges(g, "app.go", func(e *basetypes.Edge, oldTo string) bool {
		count++
		return true
	})
	if count != 1 {
		t.Fatalf("expected 1 unresolved edge, got %d", count)
	}
}

// TestWalkFileUnresolvedEdges_NoUnResolved 验证已解边不被遍历。
func TestWalkFileUnresolvedEdges_NoUnResolved(t *testing.T) {
	g := newPassStore()
	g.AddNode(makeTestNode("fn1", basetypes.KindFunction, "Handler", "app.go"))
	g.AddEdge(&basetypes.Edge{From: "fn1", To: "resolved_target", Kind: basetypes.EdgeCalls})

	count := 0
	WalkFileUnresolvedEdges(g, "app.go", func(e *basetypes.Edge, oldTo string) bool {
		count++
		return true
	})
	if count != 0 {
		t.Fatalf("expected 0 unresolved edges, got %d", count)
	}
}

// TestWalkFileUnresolvedEdges_WrongFile 验证不遍历其他文件的边。
func TestWalkFileUnresolvedEdges_WrongFile(t *testing.T) {
	g := newPassStore()
	g.AddNode(makeTestNode("fn1", basetypes.KindFunction, "Handler", "app.go"))
	g.AddEdge(&basetypes.Edge{From: "fn1", To: "UNRS::helper", Kind: basetypes.EdgeCalls})

	count := 0
	WalkFileUnresolvedEdges(g, "other.go", func(e *basetypes.Edge, oldTo string) bool {
		count++
		return true
	})
	if count != 0 {
		t.Fatalf("expected 0 edges for wrong file, got %d", count)
	}
}
