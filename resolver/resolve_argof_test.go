package resolver

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestResolveArgOfByCallsiteFollowsResolvedCall 验证参数归属跟随同调用点的 calls 目标。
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
	}.ToNodeID()
	argTarget := basetypes.ToNode{
		NodeKind:   basetypes.KindFunction,
		Name:       "run",
		Language:   basetypes.LanguageJava,
		IsResolved: false,
	}.ToNodeID()
	store.AddBatch(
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

	count := New(store).ResolveAll()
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
