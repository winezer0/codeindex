package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
)

// TestBuiltinCandidateDiagnostics retains arity conflicts without making catalog nodes source candidates.
func TestBuiltinCandidateDiagnostics(t *testing.T) {
	for _, actual := range []int{0, 1} {
		t.Run(basetypes.ExactArity(actual).String(), func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "Caller", "caller.kt", basetypes.LanguageKotlin, basetypes.KindFunction)
			require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller}, nil))
			ctx := mustBuildResolverContext(t, t.Context(), store)
			one := basetypes.ExactArity(1)
			node := &basetypes.Node{Name: "run", Kind: basetypes.KindFunction, Language: caller.Language, ScopeID: caller.ScopeID, SystemLayer: basetypes.SystemLayerBuiltin, ArgCount: &one, AccessScopeState: basetypes.AccessScopeStateUnknown}
			node.InitNodeID()
			arity := basetypes.ExactArity(actual)
			target := basetypes.ToNode{Name: "run", NodeKind: basetypes.KindFunction, Language: caller.Language, ScopeID: caller.ScopeID, ArgCount: &arity}
			edge := &basetypes.Edge{From: caller.ID, To: target.ToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, ArgCount: &arity}
			for range 2 {
				require.Empty(t, filterCallCandidates(ctx, edge, []*basetypes.Node{node}, caller.Language))
				require.Empty(t, resolution.ExistingCandidateIDs(edge))
				exclusions, err := basetypes.DecodeCandidateExclusions(edge.Meta[basetypes.MetaCandidateExclusions])
				require.NoError(t, err)
				if actual == 1 {
					require.Empty(t, exclusions)
					continue
				}
				require.Equal(t, []basetypes.CandidateExclusion{{CandidateID: node.ID, Evidence: basetypes.EvidenceTypeInference, Reason: basetypes.CandidateExclusionArityConflict, Detail: basetypes.CandidateExclusionArityConflict}}, exclusions)
			}
		})
	}
}
