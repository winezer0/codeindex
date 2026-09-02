package calltarget

import (
	"testing"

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
	if applyResolvedDecision(edge, candidate, basetypes.EvidenceHeuristic, basetypes.OriginASTInferred, "test") {
		t.Fatal("candidate node must not receive a resolved call decision")
	}
	if edge.To != "unresolved.Write" || edge.ResolutionState == basetypes.ResolutionResolved {
		t.Fatalf("candidate changed call edge into a resolved target: %#v", edge)
	}
}
