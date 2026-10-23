package passes

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestRustRequiresExplicitTraitImpl rejects structural method-set inference.
func TestRustRequiresExplicitTraitImpl(t *testing.T) {
	store := newPassStore()
	nodes := []*basetypes.Node{
		{ID: "alpha", Kind: basetypes.KindType, Name: "Alpha", FilePath: "types.rs", Language: basetypes.LanguageRust},
		{ID: "alpha::hit", Kind: basetypes.KindMethod, Name: "hit", TypeName: "Alpha", FilePath: "types.rs", Language: basetypes.LanguageRust},
		{ID: "action", Kind: basetypes.KindInterface, Name: "Action", FilePath: "generic.rs", Language: basetypes.LanguageRust},
		{ID: "action::hit", Kind: basetypes.KindMethod, Name: "hit", TypeName: "Action", FilePath: "generic.rs", Language: basetypes.LanguageRust},
		{ID: "foreign", Kind: basetypes.KindType, Name: "Foreign", FilePath: "Foreign.java", Language: basetypes.LanguageJava},
		{ID: "foreign::hit", Kind: basetypes.KindMethod, Name: "hit", TypeName: "Foreign", FilePath: "Foreign.java", Language: basetypes.LanguageJava},
	}
	if err := store.AddBatchContext(t.Context(), nodes, nil); err != nil {
		t.Fatal(err)
	}
	if count := mustInferImplements(t, t.Context(), store); count != 0 {
		t.Fatalf("inferred %d Rust trait relations", count)
	}
	if err := store.AddEdgeContext(t.Context(), &basetypes.Edge{From: "alpha", To: "action", Kind: basetypes.EdgeImplements, Origin: basetypes.OriginASTResolved}); err != nil {
		t.Fatal(err)
	}
	if count := mustInferImplements(t, t.Context(), store); count != 0 {
		t.Fatalf("replaced explicit Rust relation: %d", count)
	}
}
