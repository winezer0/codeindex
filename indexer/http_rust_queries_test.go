package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/parser/basetypes"
)

// checkHTTPRustQueries separates proven payloads from pending futures, Result carriers and unknown responses.
func checkHTTPRustQueries(t *testing.T, store graph_store.Store, engine *traverse.Engine) {
	t.Helper()
	nodes := graph_testutil.AllNodes(t, t.Context(), store)
	var unknownWritable *basetypes.Node
	for _, node := range nodes {
		if node.Name == "unknown_writable_target" && basetypes.IsCallableNodeKind(node.Kind) {
			unknownWritable = node
		}
	}
	require.NotNil(t, unknownWritable)
	diagnostics, err := basetypes.ValueFlowDiagnostics(unknownWritable)
	require.NoError(t, err)
	var unknownLocated bool
	for _, diagnostic := range diagnostics {
		unknownLocated = unknownLocated || diagnostic.Code == basetypes.GapValueDefinitionMissing && diagnostic.Line > 0 && diagnostic.Column > 0
	}
	require.True(t, unknownLocated, "unknown mutable target gap must survive storage and reopening")
	unknownSource := languageBaselineEndpoint(t, nodes, "unknownWritableReader", true)
	unknownOutput := languageBaselineEndpoint(t, nodes, "unknownWritableOut", false)
	for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
		request := graphquery.QueryRequest{Starts: []string{unknownSource.ID}, Targets: []string{unknownOutput.ID}, Direction: direction,
			Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true, Scope: querypolicy.GraphScope{ScopeID: unknownSource.ScopeID}}}
		if direction == querypolicy.DirectionReverse {
			request.Starts, request.Targets = request.Targets, request.Starts
		}
		result, err := engine.QueryContext(t.Context(), request)
		require.NoError(t, err)
		var found bool
		for _, gap := range result.Gaps {
			found = found || gap.Code == basetypes.GapValueDefinitionMissing && gap.Diagnostic != nil && gap.Diagnostic.Line > 0 && gap.Diagnostic.Column > 0
		}
		require.True(t, found, "query must expose unknown mutable target gap in direction %v", direction)
	}
	blocking := languageBaselineEndpoint(t, nodes, "reqwestBlockingOut", false)
	checkHTTPConsumerResult(t, store, "rust.reqwest.blocking.content", blocking)
	checkHTTPExactClient(t, store, engine, blocking, "rust.reqwest.blocking.response")
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "reqwestBlockingInput", true), blocking, false)
	blockingBytes := languageBaselineEndpoint(t, nodes, "reqwestBlockingBytesOut", false)
	checkHTTPConsumerResult(t, store, "rust.reqwest.blocking.content", blockingBytes)
	checkHTTPExactClient(t, store, engine, blockingBytes, "rust.reqwest.blocking.response")
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "reqwestBlockingBytesInput", true), blockingBytes, false)
	for _, prefix := range []string{"reqwestJson", "reqwestBlockingJson", "reqwestCustomJson"} {
		output := languageBaselineEndpoint(t, nodes, prefix+"Out", false)
		checkHTTPUnmodeledResult(t, store, output)
		checkRustJSONCandidate(t, store, engine, output)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, prefix+"Input", true), output, false)
	}
	checkHTTPFieldCandidate(t, engine, languageBaselineEndpoint(t, nodes, "reqwestJsonDecoded", false), languageBaselineEndpoint(t, nodes, "reqwestJsonFieldOut", false))
	reader := languageBaselineEndpoint(t, nodes, "ureqReaderOut", false)
	checkHTTPConsumerResult(t, store, "rust.ureq.content", reader)
	checkHTTPExactClient(t, store, engine, reader, "rust.ureq.response")
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "ureqReaderInput", true), reader, false)
	chunkReader := languageBaselineEndpoint(t, nodes, "ureqChunkReader", false)
	chunk := languageBaselineEndpoint(t, nodes, "ureqChunkOut", false)
	checkHTTPLanguagePair(t, engine, chunkReader, chunk, true)
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "ureqChunkOld", true), chunk, true)
	for _, name := range []string{"ureqChunkBefore", "ureqChunkOther"} {
		checkHTTPLanguagePair(t, engine, chunkReader, languageBaselineEndpoint(t, nodes, name, false), false)
	}
	appendReader := languageBaselineEndpoint(t, nodes, "ureqAppendReader", false)
	appendOut := languageBaselineEndpoint(t, nodes, "ureqAppendOut", false)
	checkHTTPLanguagePair(t, engine, appendReader, appendOut, true)
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "ureqAppendOld", true), appendOut, true)
	for _, name := range []string{"ureqAppendBefore", "ureqAppendOther"} {
		checkHTTPLanguagePair(t, engine, appendReader, languageBaselineEndpoint(t, nodes, name, false), false)
	}
	slice := languageBaselineEndpoint(t, nodes, "ureqSliceOut", false)
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "ureqSliceReader", false), slice, true)
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "ureqSliceOld", true), slice, true)
	paren := languageBaselineEndpoint(t, nodes, "ureqParenOut", false)
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "ureqParenReader", false), paren, true)
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "ureqParenOld", true), paren, true)
	borrow := languageBaselineEndpoint(t, nodes, "ureqBorrowOut", false)
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "ureqBorrowReader", false), borrow, true)
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "ureqBorrowOld", true), borrow, true)
	borrowArg := languageBaselineEndpoint(t, nodes, "ureqBorrowArgOut", false)
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "ureqBorrowArgReader", false), borrowArg, true)
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "ureqBorrowArgOld", true), borrowArg, true)
	param := languageBaselineEndpoint(t, nodes, "ureqParamOut", false)
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "ureqParamReader", true), param, true)
	checkRustRetainedParameter(t, engine, languageBaselineEndpoint(t, nodes, "ureqParamBuffer", true), param)
	forward := languageBaselineEndpoint(t, nodes, "ureqForwardOut", false)
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "ureqForwardReader", true), forward, true)
	checkRustRetainedParameter(t, engine, languageBaselineEndpoint(t, nodes, "ureqForwardBuffer", true), forward)
	sliceAlias := languageBaselineEndpoint(t, nodes, "ureqSliceAliasOut", false)
	sliceAliasReader := languageBaselineEndpoint(t, nodes, "ureqSliceAliasReader", false)
	checkHTTPLanguagePair(t, engine, sliceAliasReader, sliceAlias, true)
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "ureqSliceAliasOld", true), sliceAlias, true)
	checkHTTPLanguagePair(t, engine, sliceAliasReader, languageBaselineEndpoint(t, nodes, "ureqSliceAliasBefore", false), false)
	conditional := languageBaselineEndpoint(t, nodes, "ureqConditionalOut", false)
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "ureqConditionalReader", false), conditional, true)
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "ureqConditionalOld", true), conditional, true)
	choiceReader := languageBaselineEndpoint(t, nodes, "ureqChoiceReader", false)
	for _, name := range []string{"ureqChoiceFirstOut", "ureqChoiceSecondOut"} {
		checkHTTPLanguagePair(t, engine, choiceReader, languageBaselineEndpoint(t, nodes, name, false), true)
	}
	checkHTTPLanguagePair(t, engine, choiceReader, languageBaselineEndpoint(t, nodes, "ureqChoiceOther", false), false)
	bytes := languageBaselineEndpoint(t, nodes, "reqwestBytesOut", false)
	checkHTTPConsumerResult(t, store, "rust.reqwest.content", bytes)
	checkHTTPExactClient(t, store, engine, bytes, "rust.reqwest.response")
	checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, "reqwestBytesInput", true), bytes, false)
	for _, prefix := range []string{"reqwestPending", "reqwestResult", "ureqResult", "reqwestUnknown", "ureqUnknown", "ureqUnknownReader", "reqwestBlockingResult", "reqwestBlockingUnknown"} {
		target := languageBaselineEndpoint(t, nodes, prefix+"Out", false)
		checkHTTPUnmodeledResult(t, store, target)
		checkHTTPLanguagePair(t, engine, languageBaselineEndpoint(t, nodes, prefix+"Input", true), target, true)
	}
}

// checkRustRetainedParameter requires both the original value and a possible weak update.
func checkRustRetainedParameter(t *testing.T, engine *traverse.Engine, source, target *basetypes.Node) {
	t.Helper()
	for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
		request := graphquery.QueryRequest{Starts: []string{source.ID}, Targets: []string{target.ID}, Direction: direction,
			Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true, Scope: querypolicy.GraphScope{ScopeID: source.ScopeID}}}
		if direction == querypolicy.DirectionReverse {
			request.Starts, request.Targets = request.Targets, request.Starts
		}
		result, err := engine.QueryContext(t.Context(), request)
		require.NoError(t, err)
		require.False(t, result.Truncated)
		proofs := map[string]bool{}
		for _, path := range result.Paths {
			proofs[path.ValueProof] = true
		}
		require.True(t, proofs[basetypes.ValueProofVerified], "original reference must remain available")
		require.True(t, proofs[basetypes.ValueProofCandidate], "weak update must remain visible")
		checkHTTPStateGaps(t, result.Gaps)
	}
}

// checkRustJSONCandidate preserves body reachability through an unknown generic deserializer.
func checkRustJSONCandidate(t *testing.T, store graph_store.Store, engine *traverse.Engine, output *basetypes.Node) {
	t.Helper()
	edges := graph_testutil.AllEdges(t, t.Context(), store)
	owner := ""
	for _, edge := range edges {
		if edge.Kind == basetypes.EdgeReturnsTo && edge.To == output.ID {
			owner, _ = edge.Meta[basetypes.MetaCallerCallable].(string)
		}
	}
	require.NotEmpty(t, owner)
	var source *basetypes.Node
	nodes := graph_testutil.AllNodes(t, t.Context(), store)
	for _, edge := range edges {
		if edge.Kind != basetypes.EdgeReturnsTo || edge.Meta[basetypes.MetaCallerCallable] != owner || edge.Meta[basetypes.MetaContentModel] == nil {
			continue
		}
		for _, node := range nodes {
			if node.ID == edge.From {
				source = node
			}
		}
	}
	require.NotNil(t, source)
	for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
		request := graphquery.QueryRequest{Starts: []string{source.ID}, Targets: []string{output.ID}, Direction: direction,
			Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true, Scope: querypolicy.GraphScope{ScopeID: output.ScopeID}, SourceReturnIndexes: map[string][]int{source.ID: {0}}}}
		if direction == querypolicy.DirectionReverse {
			request.Starts, request.Targets = request.Targets, request.Starts
		}
		result, err := engine.QueryContext(t.Context(), request)
		require.NoError(t, err)
		require.NotEmpty(t, result.Paths)
		require.False(t, result.Truncated)
		for _, path := range result.Paths {
			require.Equal(t, basetypes.ValueProofCandidate, path.ValueProof)
		}
		checkHTTPStateGaps(t, result.Gaps)
	}
}
