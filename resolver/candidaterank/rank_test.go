package candidaterank

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestStructural verifies additive structural evidence ranking.
func TestStructural(t *testing.T) {
	callArity := basetypes.ExactArity(1)
	candidateArity := basetypes.ExactArity(1)
	candidate := &basetypes.Node{Language: basetypes.LanguageGo, PkgName: "net/http", TypeName: "http.Client", ArgCount: &candidateArity}
	got := Structural(CallFacts{Language: basetypes.LanguageGo, ImportPath: "net/http", ReceiverType: "*Client", ArgCount: &callArity}, candidate)
	if got != 210 {
		t.Fatalf("Structural() = %d, want 210", got)
	}
	if Structural(CallFacts{}, nil) != 0 {
		t.Fatal("Structural(nil) must be zero")
	}
}

// TestSimpleTypeName verifies common qualified type forms.
func TestSimpleTypeName(t *testing.T) {
	for input, want := range map[string]string{"*http.Client": "Client", "crate::Type": "Type", "Type": "Type"} {
		if got := simpleTypeName(input); got != want {
			t.Fatalf("simpleTypeName(%q) = %q, want %q", input, got, want)
		}
	}
}
