package userrules

import (
	"testing"

	"github.com/winezer0/codeindex/others/astquery/detector"
)

func TestLoadUserRulesDataIntoUsesProvidedRegistry(t *testing.T) {
	registry := detector.NewRegistry()
	count, err := LoadUserRulesDataInto([]byte(`[[rule]]
name = "feature-flag"
[rule.query]
go = "(call_expression) @match"
`), registry)
	if err != nil {
		t.Fatalf("load user rules: %v", err)
	}
	if count != 1 || registry.Lookup("user:feature-flag") == nil {
		t.Fatalf("rule was not loaded into the supplied registry: count=%d", count)
	}
}

func TestLoadUserRulesDataIntoRejectsNilRegistry(t *testing.T) {
	if _, err := LoadUserRulesDataInto([]byte("[[rule]]"), nil); err == nil {
		t.Fatal("nil registry unexpectedly accepted")
	}
}
