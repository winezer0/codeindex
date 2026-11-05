package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/parser/basetypes"
)

// checkHTTPJavaVariants verifies actual library carriers and conservative custom lifecycle cases.
func checkHTTPJavaVariants(t *testing.T, store graph_store.Store, engine *traverse.Engine, nodes []*basetypes.Node) {
	t.Helper()
	for _, prefix := range []string{"okhttpBytes", "okhttpStream", "okhttpFirst", "okhttpSecond"} {
		target := languageBaselineEndpoint(t, nodes, prefix+"Out", false)
		checkHTTPConsumerResult(t, store, "java.okhttp.content", target)
		checkHTTPExactClient(t, store, engine, target, "java.okhttp.body")
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, prefix+"Input", true), target, false)
	}
	for _, prefix := range []string{"okhttpArbitrary", "okhttpCustom", "apacheArbitrary", "apacheCustom", "apacheOpen", "apacheSame"} {
		target := languageBaselineEndpoint(t, nodes, prefix+"Out", false)
		checkHTTPUnmodeledResult(t, store, target)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, prefix+"Input", true), target, true)
	}
	bytes := languageBaselineEndpoint(t, nodes, "apacheBytesOut", false)
	checkHTTPConsumerResult(t, store, "java.apache.content", bytes)
	checkHTTPExactClient(t, store, engine, bytes, "java.apache.entity")
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "apacheBytesInput", true), bytes, false)
	checkHTTPUnmodeledResult(t, store, languageBaselineEndpoint(t, nodes, "apacheClosedOut", false))
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "apacheClosedSource", false), languageBaselineEndpoint(t, nodes, "apacheClosedOut", false), true)
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "okhttpFirstInput", true), languageBaselineEndpoint(t, nodes, "okhttpSecondOut", false), false)
	checkHTTPJavaHomonymCalls(t, store, nodes)
}

// checkHTTPJavaHomonymCalls rejects a spurious recursive call to same-name wrappers.
func checkHTTPJavaHomonymCalls(t *testing.T, store graph_store.Store, nodes []*basetypes.Node) {
	t.Helper()
	for _, file := range []string{"ApachePrecision.java", "ApacheSameArity.java"} {
		var owner string
		for _, node := range nodes {
			if node.FilePath == file && node.Name == "executeOpen" && node.Kind == basetypes.KindMethod {
				owner = node.ID
			}
		}
		require.NotEmpty(t, owner, file)
		var calls int
		for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
			if edge.Kind == basetypes.EdgeCalls && edge.From == owner && edge.ArgCount != nil && edge.ArgCount.Contains(3) {
				calls++
				require.NotEqual(t, owner, edge.To, file)
				checkHTTPJavaHomonymCandidates(t, edge, owner)
			}
		}
		require.Equal(t, 1, calls, file)
	}
}

// checkHTTPJavaHomonymCandidates checks that a private wrapper is not an active receiver candidate.
func checkHTTPJavaHomonymCandidates(t *testing.T, edge *basetypes.Edge, owner string) {
	t.Helper()
	candidates, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
	require.NoError(t, err)
	for _, candidate := range candidates {
		require.NotEqual(t, owner, candidate.CandidateID, edge.SourceFile)
	}
}
