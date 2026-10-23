package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestPHPFunctionNamespacesSelectCanonicalSource validates namespace priority independently from extraction.
func TestPHPFunctionNamespacesSelectCanonicalSource(t *testing.T) {
	for _, mode := range []string{"namespace", "global fallback", "explicit global", "qualified", "import alias", "conditional source", "missing qualified", "ambiguous source", "stale target"} {
		t.Run(mode, func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "invoke", "caller.php", basetypes.LanguagePHP, basetypes.KindFunction)
			local := builtinBoundaryNode(t, "STRLEN", "demo.php", basetypes.LanguagePHP, basetypes.KindFunction)
			global := builtinBoundaryNode(t, "strlen", "global.php", basetypes.LanguagePHP, basetypes.KindFunction)
			local.QualName = "demo\\strlen"
			local.ID = ""
			local.InitNodeID()
			local.Meta = map[string]any{basetypes.MetaLexicalDeclaration: "2:1", basetypes.MetaNamespace: "demo", basetypes.MetaVisibility: basetypes.VisibilityPublic}
			global.Meta = map[string]any{basetypes.MetaLexicalDeclaration: "2:1", basetypes.MetaVisibility: basetypes.VisibilityPublic}
			require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, local, global}, nil))
			at := basetypes.LexicalPosition{Line: 2, Column: 1}
			function := basetypes.LexicalBindingFact{Name: "strlen", Namespace: basetypes.LexicalNamespaceFunction, Kind: basetypes.LexicalFunction, Declaration: at, VisibleFrom: at, InitializedAt: &at, Stable: true}
			localFact := function
			if mode == "conditional source" {
				localFact.InitializedAt = nil
			}
			addLexicalFile(t, store, local, []basetypes.LexicalBindingFact{localFact})
			addLexicalFile(t, store, global, []basetypes.LexicalBindingFact{function})
			if mode == "ambiguous source" {
				second := *local
				second.FilePath, second.ID = "other.php", ""
				second.InitNodeID()
				require.NoError(t, store.AddNodeContext(t.Context(), &second))
				addLexicalFile(t, store, &second, []basetypes.LexicalBindingFact{function})
			}
			var callerFacts []basetypes.LexicalBindingFact
			name := "strlen"
			if mode == "import alias" {
				name = "pick"
				callerFacts = []basetypes.LexicalBindingFact{{Name: name, Namespace: basetypes.LexicalNamespaceFunction, Kind: basetypes.LexicalImport, TypeName: "demo\\strlen", Declaration: at, VisibleFrom: at, InitializedAt: &at, Stable: true}}
			}
			addLexicalFile(t, store, caller, callerFacts)
			ctx := mustBuildResolverContext(t, t.Context(), store)
			edge := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: name, NodeKind: basetypes.KindFunction, Language: basetypes.LanguagePHP}).ToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 4, SourceCol: 1, Meta: map[string]any{basetypes.MetaNamespace: "demo", basetypes.MetaLexicalName: name, basetypes.MetaLexicalNamespace: basetypes.LexicalNamespaceFunction}}
			want := local.ID
			switch mode {
			case "global fallback":
				edge.Meta[basetypes.MetaNamespace] = "other"
				want = global.ID
			case "explicit global":
				edge.Meta[basetypes.MetaLookupQualifiedName] = "strlen"
				want = global.ID
			case "qualified":
				edge.Meta[basetypes.MetaLookupQualifiedName] = "demo\\strlen"
			case "missing qualified":
				edge.Meta[basetypes.MetaLookupQualifiedName] = "missing\\strlen"
			case "stale target":
				edge.To = local.ID
				delete(local.Meta, basetypes.MetaLexicalDeclaration)
			}
			if mode == "missing qualified" {
				require.False(t, resolvePHPSourceFunction(ctx, edge, name))
				require.True(t, phpLexicalBlocked(ctx, edge, name))
				return
			}
			require.True(t, resolvePHPSourceFunction(ctx, edge, name))
			if mode == "conditional source" || mode == "ambiguous source" || mode == "stale target" {
				require.True(t, basetypes.IsUnresolvedTarget(edge.To), "conditional declaration cannot be promoted to a known source")
				return
			}
			require.Equal(t, want, edge.To)
			require.True(t, resolvePHPSourceFunction(ctx, edge, name))
			require.Equal(t, want, edge.To, "repeat resolution preserves original lookup intent")
		})
	}
}
