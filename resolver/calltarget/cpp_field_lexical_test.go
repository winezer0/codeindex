package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestCppFieldSelectionRequiresExactReceiver rejects unresolved, conflicting and unproven members.
func TestCppFieldSelectionRequiresExactReceiver(t *testing.T) {
	for _, mode := range []string{"read", "write", "unknown receiver", "other receiver", "missing root", "missing type", "not field", "other owner", "other member", "ambiguous"} {
		t.Run(mode, func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "invoke", "caller.cpp", basetypes.LanguageCpp, basetypes.KindFunction)
			field := builtinBoundaryNode(t, "value", "caller.cpp", basetypes.LanguageCpp, basetypes.KindField)
			field.TypeName = "Alpha"
			field.StartLine, field.StartCol, field.EndLine, field.EndCol = 2, 5, 2, 10
			field.Meta = map[string]any{basetypes.MetaLexicalDeclaration: "2:5"}
			field.ID = ""
			field.InitNodeID()
			require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, field}, nil))
			at := basetypes.LexicalPosition{Line: 2, Column: 5}
			receiver := basetypes.LexicalBindingFact{Name: "client", Kind: basetypes.LexicalParameter, TypeName: "Alpha", Declaration: at, VisibleFrom: at, InitializedAt: &at}
			member := basetypes.LexicalBindingFact{Name: "value", Kind: basetypes.LexicalField, Declaration: at, VisibleFrom: at, InitializedAt: &at}
			if mode == "unknown receiver" {
				receiver.InitializedAt = nil
			}
			if mode == "other receiver" {
				receiver.TypeName = "Beta"
			}
			if mode == "other member" {
				member.Declaration.Column++
			}
			addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{receiver, member})
			ctx := mustBuildResolverContext(t, t.Context(), store)
			target := basetypes.ToNode{Name: "value", TypeName: "Alpha", Language: basetypes.LanguageCpp, NodeKind: basetypes.KindField}
			if mode == "missing type" {
				target.TypeName = ""
			}
			if mode == "not field" {
				target.NodeKind = basetypes.KindVariable
			}
			edge := &basetypes.Edge{From: caller.ID, To: target.InitToNodeID(), Kind: basetypes.EdgeReads, SourceFile: caller.FilePath, Line: 4, SourceCol: 1, Meta: map[string]any{basetypes.MetaLexicalName: "client"}}
			if mode == "write" {
				edge.Kind = basetypes.EdgeWrites
			}
			if mode == "missing root" {
				delete(edge.Meta, basetypes.MetaLexicalName)
			}
			if mode == "other owner" {
				field.TypeName = "Beta"
			}
			if mode == "ambiguous" {
				other := *field
				other.ID = "another-member"
				ctx.nodesByName["value"] = append(ctx.nodesByName["value"], &other)
			}
			if mode == "read" || mode == "write" {
				require.Equal(t, field, cppFieldCandidate(ctx, edge))
				resolved, err := New(store).resolveEdge(ctx, edge)
				require.NoError(t, err)
				require.True(t, resolved)
				require.Equal(t, field.ID, edge.To)
			} else {
				require.Nil(t, cppFieldCandidate(ctx, edge))
			}
		})
	}
	require.Nil(t, cppFieldCandidate(nil, nil))
	require.Nil(t, cppFieldCandidate(&ResolverContext{}, &basetypes.Edge{}))
}
