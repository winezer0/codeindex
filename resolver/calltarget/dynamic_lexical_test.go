package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestDynamicLexicalMissingAndChangedFacts keeps weak targets conservative across sessions.
func TestDynamicLexicalMissingAndChangedFacts(t *testing.T) {
	for _, tc := range []struct{ language, file, name string }{{"python", "caller.py", "len"}, {"javascript", "caller.js", "parseInt"}, {"typescript", "caller.ts", "parseInt"}} {
		t.Run(tc.language, func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "Caller", tc.file, tc.language, basetypes.KindFunction)
			require.NoError(t, store.AddNodeContext(t.Context(), caller))
			edge := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: tc.name, NodeKind: basetypes.KindFunction, Language: tc.language, ScopeID: caller.ScopeID, IsResolved: true, SystemLayer: basetypes.SystemLayerBuiltin}).ToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: tc.file, Line: 3, SourceCol: 1, Origin: basetypes.OriginASTResolved, ResolutionEvidence: basetypes.EvidenceSystemCatalog}
			ctx := mustBuildResolverContext(t, t.Context(), store)
			require.True(t, New(store).resolveVisibleSourceCallable(ctx, edge, tc.name))
			require.True(t, basetypes.IsUnresolvedTarget(edge.To))
			require.Equal(t, basetypes.LexicalUnknown, edge.Meta[basetypes.MetaLexicalState])
			at := basetypes.LexicalPosition{Line: 2, Column: 1}
			addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{{Name: tc.name, Kind: basetypes.LexicalParameter, Declaration: at, VisibleFrom: at, InitializedAt: &at}})
			ctx = mustBuildResolverContext(t, t.Context(), store)
			require.True(t, New(store).resolveVisibleSourceCallable(ctx, edge, tc.name))
			require.Equal(t, basetypes.LexicalBound, edge.Meta[basetypes.MetaLexicalState])
			require.True(t, edge.Meta[basetypes.MetaBuiltinShadowed].(bool))
			addLexicalFile(t, store, caller, nil)
			ctx = mustBuildResolverContext(t, t.Context(), store)
			require.True(t, refreshLexicalDecision(ctx, edge))
			require.NotContains(t, edge.Meta, basetypes.MetaLexicalState)
			require.NotContains(t, edge.Meta, basetypes.MetaBuiltinShadowed)
			edge.Origin = basetypes.OriginLSPResolved
			require.False(t, refreshLexicalDecision(ctx, edge))
		})
	}
}
