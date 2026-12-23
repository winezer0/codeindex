package dataflow

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/valueflow"
)

// TestForwardedLocationsTerminatesCycles preserves finite identities for recursive parameter forwarding.
func TestForwardedLocationsTerminatesCycles(t *testing.T) {
	graph := graph_memory.New()
	parameters := []*basetypes.Node{{ID: "a", Kind: basetypes.KindParam}, {ID: "b", Kind: basetypes.KindParam}}
	require.NoError(t, graph.AddBatchContext(t.Context(), parameters, nil))
	read := &basetypes.Node{ID: "read", Meta: (basetypes.ValueBinding{ObjectID: "b", OwnerID: "callee", Field: "value", Access: basetypes.ValueAccessRead}).Metadata()}
	reads := map[string][]*basetypes.Node{"b": {read}}
	arguments := []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeArgOf, SourceFile: "flow.go", Line: 3, SourceCol: 5, Meta: map[string]any{basetypes.MetaCallerCallable: "caller"}},
		{From: "b", To: "a", Kind: basetypes.EdgeArgOf, SourceFile: "flow.go", Line: 7, SourceCol: 5, Meta: map[string]any{basetypes.MetaCallerCallable: "callee"}},
	}
	require.NoError(t, expandForwardedLocationReads(t.Context(), graph, reads, arguments, nil, nil))
	require.Len(t, reads["a"], 1)
	require.Len(t, reads["b"], 2)
	require.Equal(t, "a", reads["a"][0].Meta[basetypes.MetaMemoryLocation])
	require.Equal(t, "caller", reads["a"][0].Meta[basetypes.MetaCallerCallable])
}

// TestForwardedLocationPolicies rejects exhausted or unavailable actual caller policies.
func TestForwardedLocationPolicies(t *testing.T) {
	missing := errors.New("caller policy unavailable")
	for _, tc := range []struct {
		name   string
		limits valueflow.Limits
		err    error
	}{
		{name: "values", limits: valueflow.Limits{MaxStates: 8, MaxLocations: 4, MaxValues: 1, MaxPathDepth: 2}},
		{name: "work", limits: valueflow.Limits{MaxStates: 1, MaxLocations: 4, MaxValues: 8, MaxPathDepth: 2}},
		{name: "invalid", limits: valueflow.Limits{}},
		{name: "missing", err: missing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			graph := graph_memory.New()
			require.NoError(t, graph.AddNodeContext(t.Context(), &basetypes.Node{ID: "parameter", Kind: basetypes.KindParam}))
			reads := map[string][]*basetypes.Node{"target": {{ID: "read", Meta: (basetypes.ValueBinding{ObjectID: "target", OwnerID: "callee", Field: "value", Access: basetypes.ValueAccessRead}).Metadata()}}}
			var arguments []*basetypes.Edge
			for _, line := range []int{3, 7} {
				arguments = append(arguments, &basetypes.Edge{From: "parameter", To: "target", Kind: basetypes.EdgeArgOf, SourceFile: "flow.go", Line: line, SourceCol: 5, Meta: map[string]any{basetypes.MetaCallerCallable: "caller"}})
			}
			err := expandForwardedLocationReads(t.Context(), graph, reads, arguments, func(owner string) (valueflow.Limits, error) {
				require.Equal(t, "caller", owner)
				return tc.limits, tc.err
			}, nil)
			require.Error(t, err)
			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, expandForwardedLocationReads(ctx, graph_memory.New(), nil, nil, nil, nil), context.Canceled)
}
