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

// TestRustNamedImportUsesScopedExactPathWhenModuleIDIsMissing keeps exact
// crate module imports resolvable while retaining ambiguity across modules.
func TestRustNamedImportUsesScopedExactPathWhenModuleIDIsMissing(t *testing.T) {
	module := func(id, moduleID string) *basetypes.Node {
		return &basetypes.Node{
			ID: id, Name: "Own", Kind: basetypes.KindType, Language: basetypes.LanguageRust,
			ScopeID: "scope", ProjectID: "project", UnitKind: basetypes.CodeUnitKindModule,
			UnitID:   "scope\x00project\x00rust\x00module\x00" + moduleID + "\x00src/ptr",
			FilePath: "src/ptr.rs", PkgName: "src", Meta: map[string]any{basetypes.MetaModuleName: moduleID},
		}
	}
	binding := graph_store.ImportBinding{
		ScopeID: "scope", ProjectID: "project", Language: basetypes.LanguageRust,
		FilePath: "src/error.rs", ImportPath: "crate::ptr", BindingKind: basetypes.ImportBindingKindNamed,
		ImportedName: "Own",
	}
	binding.UnitHint.UnitKind = basetypes.CodeUnitKindModule
	binding.UnitHint.LogicalPath = "crate/ptr"

	t.Run("unique module", func(t *testing.T) {
		want := module("own", "crate-a")
		target, candidates, state := BindingTargetUnit(binding, []*basetypes.Node{want})
		if target != want.UnitID || state != basetypes.ResolutionResolved || !reflect.DeepEqual(candidates, []string{want.UnitID}) {
			t.Fatalf("target = %q, candidates = %v, state = %v", target, candidates, state)
		}
	})

	t.Run("duplicate module path remains ambiguous", func(t *testing.T) {
		left, right := module("own-a", "crate-a"), module("own-b", "crate-b")
		target, candidates, state := BindingTargetUnit(binding, []*basetypes.Node{left, right})
		want := []string{left.UnitID, right.UnitID}
		if want[0] > want[1] {
			want[0], want[1] = want[1], want[0]
		}
		if target != "" || state != basetypes.ResolutionAmbiguous || !reflect.DeepEqual(candidates, want) {
			t.Fatalf("target = %q, candidates = %v, state = %v; want ambiguous %v", target, candidates, state, want)
		}
	})
}

func TestRustImportBindingModuleIDSelectsCargoTarget(t *testing.T) {
	targetNode := func(id, targetID string) *basetypes.Node {
		return &basetypes.Node{
			ID: id, Name: "Own", Kind: basetypes.KindType, Language: basetypes.LanguageRust,
			ScopeID: "scope", ProjectID: "project", UnitKind: basetypes.CodeUnitKindModule,
			UnitID: "unit-" + targetID, FilePath: "src/ptr.rs", PkgName: "sample_api",
			Meta: map[string]any{
				basetypes.MetaModuleName: "sample-app", basetypes.MetaRustTargetID: targetID,
				basetypes.MetaRustTargetState: string(basetypes.RustCrateTargetResolved),
			},
		}
	}
	first, second := targetNode("first", "lib-target"), targetNode("second", "bin-target")
	binding := graph_store.ImportBinding{
		ScopeID: "scope", ProjectID: "project", Language: basetypes.LanguageRust,
		FilePath: "src/main.rs", ImportPath: "crate::ptr", BindingKind: basetypes.ImportBindingKindNamed, ImportedName: "Own",
		UnitHint: basetypes.CodeUnitHint{UnitKind: basetypes.CodeUnitKindModule, ModuleID: "bin-target", LogicalPath: "crate/ptr"},
	}
	target, candidates, state := BindingTargetUnit(binding, []*basetypes.Node{first, second})
	if target != second.UnitID || state != basetypes.ResolutionResolved || !reflect.DeepEqual(candidates, []string{second.UnitID}) {
		t.Fatalf("target = %q, candidates = %v, state = %q", target, candidates, state)
	}
}

// TestRustModDeclarationUsesCallerRelativePathWhenHintUsesLocalName resolves
// `mod service;` within its crate without collapsing duplicate crate modules.
func TestRustModDeclarationUsesCallerRelativePathWhenHintUsesLocalName(t *testing.T) {
	module := func(id, crateID string) *basetypes.Node {
		return &basetypes.Node{
			ID: id, Name: "run", Kind: basetypes.KindFunction, Language: basetypes.LanguageRust,
			ScopeID: "scope", ProjectID: "project", UnitKind: basetypes.CodeUnitKindModule,
			UnitID:   "scope\x00project\x00rust\x00module\x00" + crateID + "\x00src/service",
			FilePath: "src/service.rs", PkgName: "src", Meta: map[string]any{basetypes.MetaModuleName: crateID},
		}
	}
	binding := graph_store.ImportBinding{
		ScopeID: "scope", ProjectID: "project", Language: basetypes.LanguageRust,
		FilePath: "src/main.rs", ImportPath: "service", LocalName: "service",
		BindingKind: basetypes.ImportBindingKindNamespace, ModuleClass: basetypes.ModuleLocalProject,
		UnitHint: basetypes.CodeUnitHint{UnitKind: basetypes.CodeUnitKindModule, ModuleID: "service", LogicalPath: "service"},
	}

	t.Run("unique module within the same crate", func(t *testing.T) {
		want := module("service.run", "crate-a")
		target, candidates, state := BindingTargetUnit(binding, []*basetypes.Node{want})
		if target != want.UnitID || state != basetypes.ResolutionResolved || !reflect.DeepEqual(candidates, []string{want.UnitID}) {
			t.Fatalf("target = %q, candidates = %v, state = %v", target, candidates, state)
		}
	})

	t.Run("same module path across crates remains ambiguous", func(t *testing.T) {
		left, right := module("service.run.a", "crate-a"), module("service.run.b", "crate-b")
		target, candidates, state := BindingTargetUnit(binding, []*basetypes.Node{left, right})
		want := []string{left.UnitID, right.UnitID}
		if want[0] > want[1] {
			want[0], want[1] = want[1], want[0]
		}
		if target != "" || state != basetypes.ResolutionAmbiguous || !reflect.DeepEqual(candidates, want) {
			t.Fatalf("target = %q, candidates = %v, state = %v; want ambiguous %v", target, candidates, state, want)
		}
	})
}
