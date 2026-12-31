package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestJavaLexicalNamespacesAndDeclarationIdentity separates method occupancy from value names.
func TestJavaLexicalNamespacesAndDeclarationIdentity(t *testing.T) {
	store := newTestStore()
	caller := builtinBoundaryNode(t, "Caller", "Caller.java", basetypes.LanguageJava, basetypes.KindMethod)
	require.NoError(t, store.AddNodeContext(t.Context(), caller))
	at := basetypes.LexicalPosition{Line: 2, Column: 7}
	overload := basetypes.LexicalPosition{Line: 4, Column: 7}
	addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{
		{Name: "pick", Namespace: basetypes.LexicalNamespaceMethod, Kind: basetypes.LexicalFunction, Declaration: at, AdditionalDeclarations: []basetypes.LexicalPosition{overload}, VisibleFrom: at, InitializedAt: &at},
		{Name: "pick", Namespace: basetypes.LexicalNamespaceValue, Kind: basetypes.LexicalParameter, Declaration: at, VisibleFrom: at, InitializedAt: &at},
		{Name: "Shape", Namespace: basetypes.LexicalNamespaceType, Kind: basetypes.LexicalType, Declaration: at, VisibleFrom: at, InitializedAt: &at},
	})
	ctx := mustBuildResolverContext(t, t.Context(), store)
	edge := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: "pick", Language: basetypes.LanguageJava, NodeKind: basetypes.KindFunction}).InitToNodeID(), SourceFile: caller.FilePath, Line: 8, SourceCol: 1, Meta: map[string]any{basetypes.MetaLexicalNamespace: basetypes.LexicalNamespaceMethod}}
	require.Equal(t, basetypes.LexicalFunction, lexicalLookup(ctx, edge, "pick").Binding.Kind)
	for _, test := range []struct {
		identity, file string
		want           bool
	}{
		{"2:7", "Caller.java", true}, {"4:7", "Caller.java", true}, {"6:7", "Caller.java", false}, {"2:7", "Other.java", false},
	} {
		node := &basetypes.Node{FilePath: test.file, Meta: map[string]any{basetypes.MetaLexicalDeclaration: test.identity}}
		require.Equal(t, test.want, lexicalCandidateVisible(ctx, edge, node), test.identity+test.file)
	}
	edge.Meta[basetypes.MetaLexicalNamespace] = basetypes.LexicalNamespaceValue
	edge.Meta[basetypes.MetaLexicalName] = "pick"
	require.Equal(t, basetypes.LexicalParameter, lexicalLookup(ctx, edge, "ignored").Binding.Kind)
	edge.To = (basetypes.ToNode{Name: "Shape", Language: basetypes.LanguageJava, NodeKind: basetypes.KindType}).InitToNodeID()
	delete(edge.Meta, basetypes.MetaLexicalName)
	require.Equal(t, basetypes.LexicalType, lexicalLookup(ctx, edge, "Shape").Binding.Kind)
}
