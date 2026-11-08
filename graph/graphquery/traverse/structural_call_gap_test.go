package traverse

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

func TestStructuralCallThroughGaps(t *testing.T) {
	arg := &basetypes.Edge{Kind: basetypes.EdgeArgOf, From: "input", To: "function", SourceFile: "call.php", Line: 7, SourceCol: 3}
	ret := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, From: "function", To: "output"}
	paths := []Path{{Edges: []*basetypes.Edge{arg, ret}}, {Edges: []*basetypes.Edge{ret, arg}}}
	gaps := structuralCallThroughGaps(nil, paths)
	require.Len(t, gaps, 1)
	require.Equal(t, basetypes.GapOpaqueValueFlow, gaps[0].Code)
	require.Equal(t, "input", gaps[0].From)
	require.Equal(t, "output", gaps[0].To)
	require.Equal(t, "call.php", gaps[0].Diagnostic.FilePath)
	require.Equal(t, 7, gaps[0].Diagnostic.Line)
	require.Equal(t, 3, gaps[0].Diagnostic.Column)
}

func TestStructuralCallThroughWithVerifiedModeledEdgeHasNoGap(t *testing.T) {
	meta := func() map[string]any {
		return map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occurrence"}
	}
	arg := &basetypes.Edge{Kind: basetypes.EdgeArgOf, From: "input", To: "function", SourceFile: "call.go", Line: 7, SourceCol: 3, Meta: meta()}
	ret := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, From: "function", To: "output", Meta: meta()}
	modeled := &basetypes.Edge{Kind: basetypes.EdgeValueFlow, From: "input", To: "output", Meta: meta()}
	modeled.Meta[basetypes.MetaContentModel] = "go.fmt.Sprintf"
	modeled.Meta[basetypes.MetaValueProof] = basetypes.ValueProofVerified

	gaps := structuralCallThroughGaps(nil, []Path{{Edges: []*basetypes.Edge{arg, ret}}, {Edges: []*basetypes.Edge{modeled}}})
	require.Empty(t, gaps)
}

func TestStructuralCallThroughDoesNotTrustUnrelatedOrCandidateValueFlow(t *testing.T) {
	meta := func() map[string]any {
		return map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occurrence"}
	}
	arg := &basetypes.Edge{Kind: basetypes.EdgeArgOf, From: "input", To: "function", Meta: meta()}
	ret := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, From: "function", To: "output", Meta: meta()}
	modeled := &basetypes.Edge{Kind: basetypes.EdgeValueFlow, From: "input", To: "output", Meta: meta()}
	modeled.Meta[basetypes.MetaContentModel] = "go.fmt.Sprintf"
	modeled.Meta[basetypes.MetaValueProof] = basetypes.ValueProofCandidate
	gaps := structuralCallThroughGaps(nil, []Path{{Edges: []*basetypes.Edge{arg, ret}}, {Edges: []*basetypes.Edge{modeled}}})
	require.Len(t, gaps, 1)
	require.Equal(t, basetypes.GapOpaqueValueFlow, gaps[0].Code)
}
