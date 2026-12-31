package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestCppHeaderNamesRequireNamespaceEvidence prevents header visibility from substituting for ADL.
func TestCppHeaderNamesRequireNamespaceEvidence(t *testing.T) {
	for _, mode := range []string{"global", "namespace", "using declaration"} {
		t.Run(mode, func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "invoke", "caller.cpp", basetypes.LanguageCpp, basetypes.KindFunction)
			callee := builtinBoundaryNode(t, "choose", "api.hpp", basetypes.LanguageCpp, basetypes.KindFunction)
			callee.StartLine, callee.StartCol, callee.EndLine, callee.EndCol = 2, 5, 2, 20
			callee.Meta = map[string]any{basetypes.MetaLexicalDeclaration: "2:5"}
			if mode != "global" {
				callee.QualName = "A::choose"
			}
			callee.ID = ""
			callee.InitNodeID()
			require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, callee}, nil))
			at := basetypes.LexicalPosition{Line: 2, Column: 5}
			fact := basetypes.LexicalBindingFact{Name: "choose", Kind: basetypes.LexicalFunction, Declaration: at, VisibleFrom: at, InitializedAt: &at}
			addLexicalFile(t, store, callee, []basetypes.LexicalBindingFact{fact})
			var imports []basetypes.LexicalBindingFact
			if mode == "using declaration" {
				fact.Kind, fact.TypeName = basetypes.LexicalImport, "A::choose"
				imports = append(imports, fact)
			}
			addLexicalFile(t, store, caller, imports)
			ctx := mustBuildResolverContext(t, t.Context(), store)
			key := importBindingFileKey{scopeID: caller.ScopeID, filePath: caller.FilePath}
			ctx.bindingsByFile[key] = []graph_store.ImportBinding{{Language: basetypes.LanguageCpp, TargetUnitID: callee.UnitID, ResolutionState: basetypes.ResolutionResolved, StartLine: 1}}
			edge := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: "choose", Language: basetypes.LanguageCpp, NodeKind: basetypes.KindFunction}).InitToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 4, SourceCol: 1, Meta: map[string]any{basetypes.MetaLexicalName: "choose"}}
			require.False(t, cppLexicalBlocked(ctx, edge, "choose"))
			visible, applicable := cppLexicalCandidate(ctx, edge, callee)
			require.True(t, applicable)
			require.Equal(t, mode != "namespace", visible)
			if mode == "namespace" {
				edge.Meta[basetypes.MetaCallablePolicyRejectedCount] = 99
				require.Empty(t, filterCallCandidates(ctx, edge, []*basetypes.Node{callee}, basetypes.LanguageCpp))
				require.NotContains(t, edge.Meta, basetypes.MetaCallablePolicyRejectedCount)
			}
		})
	}
}
