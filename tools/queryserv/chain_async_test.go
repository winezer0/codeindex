package queryserv

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestNativeAsyncChainFacts preserves native execution modes on both authoritative backends.
func TestNativeAsyncChainFacts(t *testing.T) {
	for _, sqlite := range []bool{false, true} {
		for _, test := range []struct {
			name, mode string
			awaited    bool
			want       chainfuncsflow.Transition
		}{
			{"ordinary", "", false, chainfuncsflow.TransitionCall},
			{"eager", basetypes.CallableAsyncEager, false, chainfuncsflow.TransitionAsyncCall},
			{"deferred", basetypes.CallableAsyncDeferred, false, ""},
			{"await-eager", basetypes.CallableAsyncEager, true, chainfuncsflow.TransitionAwait},
			{"await-deferred", basetypes.CallableAsyncDeferred, true, chainfuncsflow.TransitionAwait},
		} {
			t.Run(test.name+map[bool]string{true: "/sqlite", false: "/memory"}[sqlite], func(t *testing.T) {
				nodes, edges, _, _ := asyncCoverageFixture()
				if test.mode != "" {
					nodes[1].Meta = map[string]any{basetypes.MetaCallableExecution: test.mode}
				}
				edge := edgeInfo(edges[0])
				if test.awaited {
					edge.Meta = map[string]any{basetypes.MetaCallResultAwaited: true}
				}
				s := dispatchService(t, sqlite, nodes, edges...)
				got, err := s.QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: toolscontract.GraphPath{NodeIDs: []string{nodes[0].ID, nodes[1].ID}, Edges: []toolscontract.EdgeInfo{edge}}})
				require.NoError(t, err)
				require.Equal(t, test.want, got.Chain.Edges[0].Transition)
				if test.want == "" {
					require.NotEmpty(t, got.ProjectionFailure)
				} else {
					require.Empty(t, got.ProjectionFailure)
				}
			})
		}
	}
}

// TestAsyncBindingTransitions applies the same semantics to parameter entry and result return.
func TestAsyncBindingTransitions(t *testing.T) {
	target := &basetypes.Node{Meta: map[string]any{basetypes.MetaCallableExecution: basetypes.CallableAsyncDeferred}}
	for _, kind := range []basetypes.EdgeKind{basetypes.EdgeArgOf, basetypes.EdgeReturnsTo} {
		edge := toolscontract.EdgeInfo{Kind: kind}
		require.Empty(t, chainArgumentTransition(edge, target))
		require.Empty(t, chainResultTransition(edge, target))
		edge.Meta = map[string]any{basetypes.MetaCallResultAwaited: true}
		require.Equal(t, chainfuncsflow.TransitionAwait, chainArgumentTransition(edge, target))
		require.Equal(t, chainfuncsflow.TransitionAwaitReturn, chainResultTransition(edge, target))
		require.Equal(t, kind, edge.Kind)
	}
}
