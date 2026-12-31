package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestKotlinCanonicalImportVisibility isolates canonical imports from missing metadata and unrelated units.
func TestKotlinCanonicalImportVisibility(t *testing.T) {
	for _, mode := range []string{"canonical", "missing", "ambiguous", "conflict", "later conflict", "shadowed", "unknown", "other scope"} {
		t.Run(mode, func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "caller", "Caller.kt", basetypes.LanguageKotlin, basetypes.KindFunction)
			require.NoError(t, store.AddNodeContext(t.Context(), caller))
			at := basetypes.LexicalPosition{Line: 2, Column: 1}
			fact := basetypes.LexicalBindingFact{Name: "runService", Kind: basetypes.LexicalImport, Declaration: at, VisibleFrom: at, InitializedAt: &at}
			if mode == "shadowed" {
				fact.Kind = basetypes.LexicalParameter
			}
			if mode == "unknown" {
				fact.InitializedAt = nil
			}
			addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{fact})
			ctx := mustBuildResolverContext(t, t.Context(), store)
			key := importBindingFileKey{scopeID: caller.ScopeID, filePath: caller.FilePath}
			binding := graph_store.ImportBinding{LocalName: "runService", ImportedName: "execute", ImportPath: "alpha", TargetUnitID: "alpha-unit", BindingKind: basetypes.ImportBindingKindNamed, ResolutionState: basetypes.ResolutionResolved, StartLine: 2, StartCol: 1}
			if mode == "ambiguous" {
				binding.ResolutionState = basetypes.ResolutionAmbiguous
			}
			if mode == "other scope" {
				key.scopeID = "unrelated-scope"
			}
			ctx.bindingsByLocal[key] = map[string][]graph_store.ImportBinding{"runService": {binding}}
			if mode == "missing" {
				delete(ctx.bindingsByLocal, key)
			}
			if mode == "conflict" || mode == "later conflict" {
				conflict := binding
				conflict.TargetUnitID, conflict.ImportPath = "beta-unit", "beta"
				if mode == "later conflict" {
					conflict.StartLine = 3
				}
				ctx.bindingsByLocal[key]["runService"] = append(ctx.bindingsByLocal[key]["runService"], conflict)
			}
			edge := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: "runService", NodeKind: basetypes.KindFunction, Language: basetypes.LanguageKotlin}).InitToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 8, SourceCol: 1}
			require.Equal(t, mode != "canonical", lexicalBuiltinShadow(ctx, edge, "runService"))
			candidate := &basetypes.Node{Name: "execute", FilePath: "alpha/Service.kt", UnitID: "alpha-unit", ScopeID: caller.ScopeID}
			// Unknown occupancy may retain candidates, but the shadow gate prevents confirmation.
			require.Equal(t, mode == "canonical" || mode == "unknown", lexicalCandidateVisible(ctx, edge, candidate))
			if mode != "canonical" {
				return
			}
			for _, change := range []string{"unit", "scope", "name"} {
				wrong := *candidate
				switch change {
				case "unit":
					wrong.UnitID = "beta-unit"
				case "scope":
					wrong.ScopeID = "other"
				case "name":
					wrong.Name = "other"
				}
				require.False(t, lexicalCandidateVisible(ctx, edge, &wrong), change)
			}
		})
	}
}
