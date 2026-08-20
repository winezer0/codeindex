package resolver

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestFilterCallCandidatesUsesArityRanges(t *testing.T) {
	finite := mustResolverArity(t, "1..8")
	unbounded := mustResolverArity(t, "2..*")
	call := basetypes.ExactArity(5)
	edge := &basetypes.Edge{Kind: basetypes.EdgeCalls, ArgCount: &call}
	candidates := []*basetypes.Node{
		{ID: "finite", Kind: basetypes.KindFunction, Name: "run", ArgCount: &finite},
		{ID: "unbounded", Kind: basetypes.KindFunction, Name: "run", ArgCount: &unbounded},
	}
	got := filterCallCandidates(&ResolverContext{}, edge, candidates, basetypes.LanguageGo)
	if len(got) != 2 {
		t.Fatalf("matched candidates = %d, want 2", len(got))
	}

	call = basetypes.ExactArity(9)
	edge.ArgCount = &call
	got = filterCallCandidates(&ResolverContext{}, edge, candidates, basetypes.LanguageGo)
	if len(got) != 1 || got[0].ID != "unbounded" {
		t.Fatalf("matched candidates = %#v, want unbounded only", got)
	}
}

func mustResolverArity(t *testing.T, raw string) basetypes.ArityRange {
	t.Helper()
	value, err := basetypes.ParseArityRange(raw)
	if err != nil {
		t.Fatal(err)
	}
	return value
}
