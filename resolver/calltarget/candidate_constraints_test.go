package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestCallConstraintsRetainCompatibleExtensionMethods preserves the language-owned reduced-call rules.
func TestCallConstraintsRetainCompatibleExtensionMethods(t *testing.T) {
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Language: basetypes.LanguageCSharp, ScopeID: "scope"}
	candidate := &basetypes.Node{ID: "extension", Kind: basetypes.KindMethod, Language: basetypes.LanguageCSharp, Name: "Run", TypeName: "Extensions", ScopeID: "scope", Meta: map[string]any{basetypes.MetaCSharpExtensionReceiver: "Value"}}
	edge := &basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls, To: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", Method: "Run", TypeName: "Value", Language: basetypes.LanguageCSharp}.InitToNodeID(), Meta: map[string]any{basetypes.MetaReceiverType: "Value", basetypes.MetaReceiverEvidence: basetypes.ReceiverEvidenceTyped, basetypes.MetaLexicalName: "value"}}
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}}
	_, conflict := callCandidateConflict(ctx, edge, candidate)
	require.False(t, conflict, "extension owner type differs legally from its receiver type")
}
