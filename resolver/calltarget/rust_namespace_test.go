package calltarget

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestRustImportedNamespace requires a stable explicit external crate binding at the actual source position.
func TestRustImportedNamespace(t *testing.T) {
	for _, mode := range []string{"exact", "nested exact", "nested missing path", "nested mismatch", "nested invalid", "missing import", "source unit", "ambiguous", "source shadow", "unstable", "method", "other language"} {
		t.Run(mode, func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "run", "main.rs", basetypes.LanguageRust, basetypes.KindFunction)
			require.NoError(t, store.AddNodeContext(t.Context(), caller))
			at := basetypes.LexicalPosition{Line: 1, Column: 1}
			fact := basetypes.LexicalBindingFact{Name: "reqwest", Kind: basetypes.LexicalImport, Namespace: basetypes.LexicalNamespaceType, Declaration: at, VisibleFrom: at, InitializedAt: &at, Stable: true}
			if mode == "source shadow" {
				fact.Kind = basetypes.LexicalType
			}
			if mode == "unstable" {
				fact.Stable = false
			}
			addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{fact})
			ctx := mustBuildResolverContext(t, t.Context(), store)
			binding := graph_store.ImportBinding{Language: basetypes.LanguageRust, LocalName: "reqwest", ImportPath: "reqwest", BindingKind: basetypes.ImportBindingKindNamespace}
			if mode == "source unit" {
				binding.TargetUnitID = "local"
			}
			if mode == "ambiguous" {
				binding.ResolutionState = basetypes.ResolutionAmbiguous
			}
			if mode != "missing import" {
				ctx.bindingsByFile[importBindingFileKey{scopeID: caller.ScopeID, filePath: caller.FilePath}] = []graph_store.ImportBinding{binding}
			}
			target := basetypes.ToNode{Name: "get", TypeName: "reqwest", NodeKind: basetypes.KindFunction, Language: basetypes.LanguageRust}
			if mode == "method" {
				target.NodeKind = basetypes.KindMethod
			}
			if mode == "other language" {
				target.Language = basetypes.LanguageGo
			}
			if strings.HasPrefix(mode, "nested") {
				target.TypeName = "reqwest::Client"
			}
			if mode == "nested invalid" {
				target.TypeName = "reqwest::::Client"
			}
			edge := &basetypes.Edge{From: caller.ID, To: target.InitToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 3, SourceCol: 1, Meta: map[string]any{}}
			if mode == "nested exact" || mode == "nested invalid" {
				edge.Meta[basetypes.MetaRustPath] = target.TypeName + "::get"
			}
			if mode == "nested mismatch" {
				edge.Meta[basetypes.MetaRustPath] = "reqwest::other::get"
			}
			imported, ok := rustImportedNamespace(ctx, edge, target)
			if mode == "exact" || mode == "nested exact" {
				require.True(t, ok)
				wantPath := "reqwest"
				if mode == "nested exact" {
					wantPath += "::Client"
				}
				require.Equal(t, wantPath, imported.importPath)
				require.Equal(t, "get", imported.name)
			} else {
				require.False(t, ok)
			}
		})
	}
}
