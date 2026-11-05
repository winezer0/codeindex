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
