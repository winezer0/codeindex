package calltarget

import (
	"testing"

	"github.com/winezer0/codeindex/resolver/candidatepipeline"
	"github.com/winezer0/parser/basetypes"
)

func TestCallCandidateCacheUsesSymbolAndConstraints(t *testing.T) {
	ctx := &ResolverContext{callCandidateCache: make(map[string]candidatepipeline.Evaluation)}
	zero := basetypes.ExactArity(0)
	one := basetypes.ExactArity(1)
	candidates := []*basetypes.Node{
		{ID: "zero", Kind: basetypes.KindFunction, Name: "Run", ArgCount: &zero},
		{ID: "one", Kind: basetypes.KindFunction, Name: "Run", ArgCount: &one},
	}
	target := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Run", FilePath: "a.go", StartLine: 2, StartCol: 4}
	edge := &basetypes.Edge{From: "caller", To: target.ToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: "main.go", ArgCount: &zero}

	got := filterCallCandidates(ctx, edge, candidates, basetypes.LanguageGo)
	if len(got) != 1 || got[0].ID != "zero" {
		t.Fatalf("zero-arity candidates = %#v", got)
	}
	got[0] = nil
	if cached := filterCallCandidates(ctx, edge, candidates, basetypes.LanguageGo); len(cached) != 1 || cached[0] == nil {
		t.Fatal("cache result must be returned as an isolated slice")
	}

	edge.ArgCount = &one
	if got := filterCallCandidates(ctx, edge, candidates, basetypes.LanguageGo); len(got) != 1 || got[0].ID != "one" {
		t.Fatalf("one-arity candidates = %#v", got)
	}
	if len(ctx.callCandidateCache) != 2 {
		t.Fatalf("cache partitions = %d, want 2", len(ctx.callCandidateCache))
	}
	edge.ArgCount = &zero
	if got := filterCallCandidates(ctx, edge, candidates[1:], basetypes.LanguageGo); len(got) != 0 {
		t.Fatalf("different candidate input reused stale cache: %#v", got)
	}
}
