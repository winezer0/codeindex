package calltarget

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

// TestFilterCallCandidatesRejectsNonCallableNameMatches verifies call providers never admit fields or types.
func TestFilterCallCandidatesRejectsNonCallableNameMatches(t *testing.T) {
	edge := &basetypes.Edge{Kind: basetypes.EdgeCalls}
	callable := &basetypes.Node{ID: "function", Kind: basetypes.KindFunction, Name: "Run"}
	closure := &basetypes.Node{ID: "closure", Kind: basetypes.KindClosure, Name: "Run"}
	candidates := []*basetypes.Node{
		callable,
		closure,
		{ID: "field", Kind: basetypes.KindField, Name: "Run"},
		{ID: "type", Kind: basetypes.KindType, Name: "Run"},
	}
	got := filterCallCandidates(&ResolverContext{}, edge, candidates, basetypes.LanguageGo)
	if len(got) != 2 || got[0] != callable || got[1] != closure {
		t.Fatalf("call candidates = %#v, want function and closure", got)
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
