package traverse

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

func TestAsyncInternalReturnRequiresOwnedCandidate(t *testing.T) {
	state := pathState{}
	state.path.Edges = append(state.path.Edges, &basetypes.Edge{Kind: basetypes.EdgeValueFlow, To: "worker"})
	edge := &basetypes.Edge{From: "worker", Meta: map[string]any{basetypes.MetaAsyncCallbackInvocation: true, basetypes.MetaCandidate: true}}
	fact := basetypes.DataflowFact{CalleeTarget: "worker", CallerCallable: "caller", CallSiteID: "site", OccurrenceID: "occurrence"}
	require.True(t, asyncInternalReturn(state, edge, fact))
	for _, field := range []string{"candidate", "async", "target", "caller", "site", "occurrence", "previous"} {
		t.Run(field, func(t *testing.T) {
			candidate := *edge
			candidate.Meta = map[string]any{basetypes.MetaAsyncCallbackInvocation: true, basetypes.MetaCandidate: true}
			metadata := fact
			path := state
			switch field {
			case "candidate":
				candidate.Meta[basetypes.MetaCandidate] = false
			case "async":
				candidate.Meta[basetypes.MetaAsyncCallbackInvocation] = false
			case "target":
				metadata.CalleeTarget = "other"
			case "caller":
				metadata.CallerCallable = ""
			case "site":
				metadata.CallSiteID = ""
			case "occurrence":
				metadata.OccurrenceID = ""
			case "previous":
				path.path.Edges = []*basetypes.Edge{{Kind: basetypes.EdgeValueFlow, To: "other"}}
			}
			require.False(t, asyncInternalReturn(path, &candidate, metadata))
		})
	}
}
