package catalogcandidate

import (
	"errors"
	"testing"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// TestRankFunctions verifies filtering, ranking, and stable package ordering.
func TestRankFunctions(t *testing.T) {
	exact := basetypes.ExactArity(2)
	other := basetypes.ExactArity(1)
	candidates := []stdlib.FunctionCandidate{
		{Function: stdlib.Function{PackagePath: "z", Name: "Run", ArgCount: &exact}},
		{Function: stdlib.Function{PackagePath: "a", Name: "Run", ArgCount: &exact}},
		{Function: stdlib.Function{PackagePath: "x", Name: "Run", ArgCount: &other}},
	}
	got := RankFunctions(&exact, candidates)
	if len(got) != 2 || got[0].Function.PackagePath != "a" || got[1].Function.PackagePath != "z" || got[0].Rank != 40 {
		t.Fatalf("RankFunctions() = %#v", got)
	}
}

// TestMaterialize verifies accepted, truncated, nil-adapter, and error execution.
func TestMaterialize(t *testing.T) {
	calls := 0
	adapter := func(value string) (string, error) { calls++; return value + "!", nil }
	got, err := Materialize(PlanCandidates([]string{"a", "b"}, 2), adapter)
	if err != nil || len(got) != 2 || got[0] != "a!" || calls != 2 {
		t.Fatalf("Materialize() = %#v, %v, calls=%d", got, err, calls)
	}
	got, err = Materialize(PlanCandidates([]string{"a", "b"}, 1), adapter)
	if err != nil || got != nil || calls != 2 {
		t.Fatalf("truncated Materialize() = %#v, %v, calls=%d", got, err, calls)
	}
	if got, err = Materialize[string, string](PlanCandidates([]string{"a"}, 1), nil); err != nil || got != nil {
		t.Fatalf("nil Materialize() = %#v, %v", got, err)
	}
	wantErr := errors.New("materialize")
	if _, err = Materialize(PlanCandidates([]string{"a"}, 1), func(string) (string, error) { return "", wantErr }); !errors.Is(err, wantErr) {
		t.Fatalf("Materialize() error = %v", err)
	}
}

// TestFindMethodsRejectsInvalidInput verifies the public empty-input contract.
func TestFindMethodsRejectsInvalidInput(t *testing.T) {
	if got := FindMethods("", "Run", "", nil, nil); got != nil {
		t.Fatalf("FindMethods() = %#v, want nil", got)
	}
}

// TestFindMethodsDiscoversAndFiltersCatalogEntries verifies normalized catalog discovery.
func TestFindMethodsDiscoversAndFiltersCatalogEntries(t *testing.T) {
	zero := basetypes.ExactArity(0)
	got := FindMethods(basetypes.LanguageGo, "Query", "net/url", &zero, nil)
	if len(got) != 1 || got[0].PackagePath != "net/url" || got[0].ReceiverType != "URL" || got[0].ModuleClass != basetypes.ModuleStandardLibrary {
		t.Fatalf("FindMethods() = %#v", got)
	}
	if rejected := FindMethods(basetypes.LanguageGo, "Query", "other/package", &zero, nil); len(rejected) != 0 {
		t.Fatalf("FindMethods(conflicting import) = %#v", rejected)
	}
}

// TestArityCompatible verifies optional and disjoint arity handling.
func TestArityCompatible(t *testing.T) {
	one := basetypes.ExactArity(1)
	two := basetypes.ExactArity(2)
	if !arityCompatible(nil, &one) || arityCompatible(&one, &two) || arityKey(nil) != "" || arityKey(&one) != one.String() {
		t.Fatal("arity helpers returned an unexpected result")
	}
}

// TestPlanCandidates verifies candidate sets are bounded before materialization.
func TestPlanCandidates(t *testing.T) {
	accepted := PlanCandidates([]string{"a", "b"}, 2)
	if accepted.Truncated || accepted.Total != 2 || len(accepted.Candidates) != 2 {
		t.Fatalf("accepted plan = %#v", accepted)
	}
	accepted.Candidates[0] = "changed"
	overflow := PlanCandidates([]string{"a", "b", "c"}, 2)
	if !overflow.Truncated || overflow.Total != 3 || overflow.Limit != 2 || len(overflow.Candidates) != 0 {
		t.Fatalf("overflow plan = %#v", overflow)
	}
}
