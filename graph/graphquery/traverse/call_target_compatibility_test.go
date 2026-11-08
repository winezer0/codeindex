package traverse

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

func TestMatchesArgumentForResolvedCallWithUnresolvedArgumentTarget(t *testing.T) {
	resolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Sprintf", QualName: "fmt.Sprintf", PkgName: "fmt", Language: basetypes.LanguageGo, SystemLayer: basetypes.SystemLayerStdlib, IsResolved: true}.ToNodeID()
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Sprintf", PkgName: "fmt", Language: basetypes.LanguageGo}.ToNodeID()
	frame := taintCallFrame{Caller: "owner", HasCaller: true, Callee: resolved, CallSiteID: "site", OccurrenceID: "occ"}
	argument := &basetypes.Edge{Kind: basetypes.EdgeArgOf, From: "input", To: unresolved, Meta: map[string]any{
		basetypes.MetaCallerCallable: "owner", basetypes.MetaCalleeTarget: unresolved,
		basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occ",
	}}
	require.True(t, frame.matchesArgument(argument, basetypes.DataflowFactFromEdge(argument)))

	for _, key := range []string{basetypes.MetaCallerCallable, basetypes.MetaCallSiteID, basetypes.MetaOccurrenceID} {
		previous := argument.Meta[key]
		argument.Meta[key] = "different"
		require.False(t, frame.matchesArgument(argument, basetypes.DataflowFactFromEdge(argument)), key)
		argument.Meta[key] = previous
	}
}
