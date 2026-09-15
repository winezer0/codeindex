package calltarget

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

func TestCandidateNodeCannotBecomeResolvedCallTarget(t *testing.T) {
	candidate := &basetypes.Node{
		ID:   "catalog.Write",
		Kind: basetypes.KindMethod,
		Name: "Write",
		Meta: map[string]any{basetypes.MetaSynthetic: true, basetypes.MetaCandidate: true},
	}
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{candidate.ID: candidate}}
	edge := &basetypes.Edge{
		From: "caller",
		To:   "unresolved.Write",
		Kind: basetypes.EdgeCalls,
	}

	if isCallableCandidate(candidate) {
		t.Fatal("candidate node must not be treated as an authoritative callable candidate")
	}
	if queueResolverRetarget(ctx, edge, candidate.ID) {
		t.Fatal("candidate node must not be used as a resolved call target")
	}
	if applyResolvedDecision(ctx, edge, candidate, basetypes.EvidenceHeuristic, basetypes.OriginASTInferred, "test") {
		t.Fatal("candidate node must not receive a resolved call decision")
	}
	if edge.To != "unresolved.Write" || edge.ResolutionState == basetypes.ResolutionResolved {
		t.Fatalf("candidate changed call edge into a resolved target: %#v", edge)
	}
}

func TestResolveAllRejectsPersistedCandidateCallTarget(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	candidateID := basetypes.ToNode{
		NodeKind: basetypes.KindMethod, Name: "Write", Method: "Write",
		TypeName: "PipeWriter", Language: basetypes.LanguageGo, IsResolved: true,
	}.ToNodeID()
	candidate := &basetypes.Node{
		ID: candidateID, Kind: basetypes.KindMethod, Name: "Write", TypeName: "PipeWriter",
		Language: basetypes.LanguageGo,
		Meta:     map[string]any{basetypes.MetaCandidate: true},
	}
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "Caller", Language: basetypes.LanguageGo}
	edge := &basetypes.Edge{
		From: caller.ID, To: candidate.ID, Kind: basetypes.EdgeCalls,
		ResolutionState: basetypes.ResolutionResolved, Origin: basetypes.OriginASTResolved,
	}
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{caller, candidate}, []*basetypes.Edge{edge}); err != nil {
		t.Fatal(err)
	}
	if _, err := New(graph).ResolveAllResult(ctx); err != nil {
		t.Fatal(err)
	}
	got := graph_testutil.OutEdges(t, ctx, graph, caller.ID)[0]
	if basetypes.IsResolvedTarget(got.To) || got.ResolutionState != basetypes.ResolutionUnresolved {
		t.Fatalf("candidate target remained authoritative: %#v", got)
	}
	if got.Meta[basetypes.MetaCandidateEvidence] == nil {
		t.Fatalf("candidate evidence missing: %#v", got.Meta)
	}
}

func TestResolveAllPromotesCompilerConfirmedExternalCandidate(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	targetID := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Write", PkgName: "net/http", TypeName: "ResponseWriter", Language: basetypes.LanguageGo, IsResolved: true}.ToNodeID()
	target := &basetypes.Node{
		ID: targetID, Kind: basetypes.KindMethod, Name: "Write", PkgName: "net/http", TypeName: "ResponseWriter", Language: basetypes.LanguageGo,
		ModuleClass: basetypes.ModuleStandardLibrary, ResolutionState: basetypes.ResolutionExternal,
		Meta: map[string]any{basetypes.MetaSynthetic: true, basetypes.MetaCandidate: true},
	}
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "Caller", Language: basetypes.LanguageGo}
	edge := &basetypes.Edge{
		From: caller.ID, To: target.ID, Kind: basetypes.EdgeCalls, TargetModuleClass: basetypes.ModuleStandardLibrary,
		ResolutionState: basetypes.ResolutionExternal, Origin: basetypes.OriginLSPResolved,
	}
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{caller, target}, []*basetypes.Edge{edge}); err != nil {
		t.Fatal(err)
	}
	if _, err := New(graph).ResolveAllResult(ctx); err != nil {
		t.Fatal(err)
	}
	got := graph_testutil.OutEdges(t, ctx, graph, caller.ID)[0]
	if got.To != target.ID || got.ResolutionState != basetypes.ResolutionExternal {
		t.Fatalf("compiler-confirmed call was downgraded: %#v", got)
	}
	canonical := graph_testutil.Node(t, ctx, graph, target.ID)
	if basetypes.IsCandidateNode(canonical) {
		t.Fatalf("compiler-confirmed target remained a candidate: %#v", canonical.Meta)
	}
}
