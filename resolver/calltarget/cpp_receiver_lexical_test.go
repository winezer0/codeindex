package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestCppReceiverSelectorProof requires lexical identity and unique visible members at every step.
func TestCppReceiverSelectorProof(t *testing.T) {
	for _, mode := range []string{"field", "pointer", "root", "wrong root", "missing member", "missing type", "ambiguous", "unknown root"} {
		t.Run(mode, func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "invoke", "caller.cpp", basetypes.LanguageCpp, basetypes.KindFunction)
			field := builtinBoundaryNode(t, "child", "caller.cpp", basetypes.LanguageCpp, basetypes.KindField)
			field.TypeName = "Parent"
			field.StartLine, field.StartCol, field.EndLine, field.EndCol = 2, 5, 2, 20
			field.Meta = map[string]any{basetypes.MetaLexicalDeclaration: "2:5", basetypes.MetaFieldType: "Child"}
			field.ID = ""
			field.InitNodeID()
			require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, field}, nil))
			at := basetypes.LexicalPosition{Line: 2, Column: 5}
			fact := basetypes.LexicalBindingFact{Name: "child", Kind: basetypes.LexicalField, Declaration: at, VisibleFrom: at, InitializedAt: &at}
			addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{fact})
			ctx := mustBuildResolverContext(t, t.Context(), store)
			selected := basetypes.LexicalLookup{State: basetypes.LexicalBound, Binding: basetypes.LexicalBindingFact{Name: "parent", TypeName: "Parent", Declaration: at}}
			edge := &basetypes.Edge{From: caller.ID, SourceFile: caller.FilePath, Line: 4, SourceCol: 1, Meta: map[string]any{basetypes.MetaReceiverPath: "parent.child"}}
			want := "Child"
			switch mode {
			case "pointer":
				edge.Meta[basetypes.MetaReceiverPath] = "parent->child"
			case "root":
				delete(edge.Meta, basetypes.MetaReceiverPath)
				want = "Parent"
			case "wrong root":
				edge.Meta[basetypes.MetaReceiverPath] = "other.child"
				want = ""
			case "missing member":
				edge.Meta[basetypes.MetaReceiverPath] = "parent.missing"
				want = ""
			case "missing type":
				delete(field.Meta, basetypes.MetaFieldType)
				want = ""
			case "ambiguous":
				other := *field
				other.ID = "other-field"
				ctx.nodesByName["child"] = append(ctx.nodesByName["child"], &other)
				want = ""
			case "unknown root":
				selected.State, want = basetypes.LexicalUnknown, ""
			}
			require.Equal(t, want, cppReceiverType(ctx, edge, selected))
		})
	}
}
