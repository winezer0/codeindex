package flowhttp

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/parser/basetypes"
)

// TestHTTPReceiverBindingsWithoutSemantic checks that parser-based evidence remains usable without compiler enrichment.
func TestHTTPReceiverBindingsWithoutSemantic(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real go-sec-code SQLite and HTTP acceptance in short mode")
	}
	root, err := testfixture.Path("others/go-sec-code")
	require.NoError(t, err)
	config := indexer.DefaultConfig()
	config.EnableLSP, config.EnableSCIP, config.EnableGoAnalysis, config.EnableSemanticPhase = false, false, false, false
	provider := httpfixture.NewIndexedWebProviderWithConfig(t, root, "receiver-no-semantic.sqlite", config)
	nodes, err := provider.FindNodesByNameContext(t.Context(), "commandResults")
	require.NoError(t, err)
	bindings := 0
	for _, node := range nodes {
		edges, err := graph_store.ReadOutEdgesStrict(t.Context(), provider, node.ID)
		require.NoError(t, err)
		for _, argument := range edges {
			if argument.Kind != basetypes.EdgeArgOf {
				continue
			}
			caller, ok := argument.Meta[basetypes.MetaCallerCallable].(string)
			require.True(t, ok)
			calls, err := graph_store.ReadOutEdgesStrict(t.Context(), provider, caller)
			require.NoError(t, err)
			require.Condition(t, func() bool { return hasMatchingReceiverCall(calls, argument) }, "argument binding lost its original call without Semantic")
			bindings++
		}
	}
	require.Positive(t, bindings)
	writes, err := provider.FindNodesByNameContext(t.Context(), "Write")
	require.NoError(t, err)
	var targets []string
	for _, node := range writes {
		targets = append(targets, node.ID)
	}
	require.NotEmpty(t, targets)
	result := querySinkSearch(t, testHandlerWithRoot(t, provider, root), "Write without Semantic", targets)
	require.NotEmpty(t, result.Paths)
}

// hasMatchingReceiverCall checks the existing exact call occurrence without guessing a target from its name.
func hasMatchingReceiverCall(calls []*basetypes.Edge, argument *basetypes.Edge) bool {
	for _, call := range calls {
		if call.Kind == basetypes.EdgeCalls && call.To == argument.To && call.SourceFile == argument.SourceFile &&
			call.Line == argument.Line && call.SourceCol == argument.SourceCol && call.Meta[basetypes.MetaSemanticSource] == nil {
			return true
		}
	}
	return false
}
