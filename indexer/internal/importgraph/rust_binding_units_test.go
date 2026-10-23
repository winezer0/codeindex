package importgraph

import (
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestRustRootCrateUnitAlternatives preserves explicit module paths outside src.
func TestRustRootCrateUnitAlternatives(t *testing.T) {
	for _, tc := range []struct {
		name, language, hint, logical string
		want                          []string
	}{
		{"root module", basetypes.LanguageRust, "crate/types", "src/types", []string{"types"}},
		{"nested module", basetypes.LanguageRust, "crate/outer/types", "src/outer/types", []string{"outer/types"}},
		{"relative module", basetypes.LanguageRust, "types", "types", []string{"types", "src/types"}},
		{"external path", basetypes.LanguageRust, "external/types", "external/types", nil},
		{"other language", basetypes.LanguageJava, "crate/types", "src/types", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			binding := graph_store.ImportBinding{Language: tc.language, FilePath: "caller.rs"}
			binding.UnitHint.LogicalPath = tc.hint
			if got := bindingLogicalPathAlternatives(binding, tc.logical); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("alternatives = %v, want %v", got, tc.want)
			}
		})
	}
}
