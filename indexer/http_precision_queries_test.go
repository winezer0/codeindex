package indexer_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/parser/basetypes"
)

type httpCatalogMethod struct{ packagePath, receiver, name string }

// checkHTTPFetchCallbackChain starts from the actual external return instead of its request URL.
func checkHTTPFetchCallbackChain(t *testing.T, store graph_store.Store, engine *traverse.Engine, target *basetypes.Node) {
	checkHTTPFetchReturnChain(t, store, engine, target, "fetchChain")
}

// checkHTTPFetchReturnChain checks the external return across the specified producer and consumer.
func checkHTTPFetchReturnChain(t *testing.T, store graph_store.Store, engine *traverse.Engine, target *basetypes.Node, owner string) {
	t.Helper()
	nodes := httpNodesByID(graph_testutil.AllNodes(t, t.Context(), store))
	var source string
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		if caller := nodes[edge.From]; edge.Kind == basetypes.EdgeCalls && caller != nil && caller.Name == owner && httpEdgeTargetIdentity(nodes, edge).Name == "fetch" {
			source = edge.To
			break
		}
	}
	require.NotEmpty(t, source)
	for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
		request := graphquery.QueryRequest{Starts: []string{source}, Targets: []string{target.ID}, Direction: direction,
			Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true, Scope: querypolicy.GraphScope{ScopeID: target.ScopeID}, SourceReturnIndexes: map[string][]int{source: {0}}}}
		if direction == querypolicy.DirectionReverse {
			request.Starts, request.Targets = request.Targets, request.Starts
		}
		result, err := engine.QueryContext(t.Context(), request)
		require.NoError(t, err)
		if len(result.Paths) == 0 {
			encoded, err := json.Marshal(result)
			require.NoError(t, err)
			t.Logf("FETCH_RETURN_DIAGNOSTIC owner=%s result=%s", owner, encoded)
		}
		require.False(t, result.Truncated)
		require.NotEmpty(t, result.Paths, "external fetch content must reach its callback consumer: %s", direction)
		for _, path := range result.Paths {
			require.Equal(t, basetypes.ValueProofCandidate, path.ValueProof)
		}
		checkHTTPStateGaps(t, result.Gaps)
	}
}

// checkHTTPUnmodeledResult forbids precise content metadata on an actual unknown result binding.
func checkHTTPUnmodeledResult(t *testing.T, store graph_store.Store, target *basetypes.Node) {
	t.Helper()
	found := false
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		if edge.Kind != basetypes.EdgeReturnsTo || edge.To != target.ID {
			continue
		}
		found = true
		require.Empty(t, edge.Meta[basetypes.MetaContentModel], "unknown result acquired a content model: %s", target.Name)
		require.NotEqual(t, true, edge.Meta[basetypes.MetaIndependentReturn])
	}
	require.True(t, found, "missing actual unknown result binding: %s", target.Name)
}

// checkHTTPCatalogMethods requires exact resolved native method identities without asserting content completeness.
func checkHTTPCatalogMethods(t *testing.T, store graph_store.Store, methods []httpCatalogMethod) {
	found := map[httpCatalogMethod]bool{}
	nodes := httpNodesByID(graph_testutil.AllNodes(t, t.Context(), store))
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		if edge.Kind != basetypes.EdgeCalls {
			continue
		}
		target := httpEdgeTargetIdentity(nodes, edge)
		if target.IsResolved {
			found[httpCatalogMethod{packagePath: target.PkgName, receiver: target.TypeName, name: target.Name}] = true
		}
	}
	for _, method := range methods {
		require.True(t, found[method], "missing native method identity: %+v", method)
	}
}

// exactHTTPClientModel identifies only finite native cases whose response content is now modeled.
func exactHTTPClientModel(language, client string) string {
	return map[string]string{
		"python/requests":  "python.requests.response",
		"python/httpx":     "python.httpx.response",
		"javascript/fetch": "javascript.fetch.response",
		"typescript/fetch": "typescript.fetch.response",
		"java/jdk":         "java.httpresponse.body",
		"java/okhttp":      "java.okhttp.body",
		"java/apache":      "java.apache.entity",
		"kotlin/ktor":      "kotlin.ktor.content",
		"kotlin/okhttp":    "kotlin.okhttp.content",
		"rust/reqwest":     "rust.reqwest.response",
		"rust/ureq":        "rust.ureq.response",
	}[language+"/"+client]
}

// checkHTTPConsumerModels requires native exact consumer bindings, beyond conservative reachability.
func checkHTTPConsumerModels(t *testing.T, store graph_store.Store, model string, names []string) {
	found := make(map[string]bool)
	nodes := httpNodesByID(graph_testutil.AllNodes(t, t.Context(), store))
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		if edge.Kind != basetypes.EdgeReturnsTo || edge.Meta[basetypes.MetaContentModel] != model {
			continue
		}
		if source := nodes[edge.From]; source != nil {
			found[source.Name] = true
		}
		require.Equal(t, basetypes.ValueProofVerified, edge.Meta[basetypes.MetaValueProof])
		require.Equal(t, true, edge.Meta[basetypes.MetaIndependentReturn])
	}
	for _, name := range names {
		require.True(t, found[name], "missing native consumer model: %s/%s; found=%v", model, name, found)
	}
}

// httpNodesByID maps graph declarations for assertions that inspect endpoint identity.
func httpNodesByID(nodes []*basetypes.Node) map[string]*basetypes.Node {
	byID := make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		byID[node.ID] = node
	}
	return byID
}

// httpEdgeTargetIdentity reads a declaration or the structured virtual endpoint.
func httpEdgeTargetIdentity(nodes map[string]*basetypes.Node, edge *basetypes.Edge) basetypes.ToNode {
	if node := nodes[edge.To]; node != nil {
		return node.IdentityTarget()
	}
	return edge.TargetIdentity()
}

// checkHTTPConsumerResult requires the exact consumer model at this particular result binding.
func checkHTTPConsumerResult(t *testing.T, store graph_store.Store, model string, target *basetypes.Node) {
	t.Helper()
	found := false
	var bindings []map[string]any
	edges := graph_testutil.AllEdges(t, t.Context(), store)
	for _, edge := range edges {
		if edge.Kind != basetypes.EdgeReturnsTo || edge.To != target.ID {
			continue
		}
		bindings = append(bindings, edge.Meta)
		if edge.Meta[basetypes.MetaContentModel] == model {
			found = true
			require.Equal(t, basetypes.ValueProofVerified, edge.Meta[basetypes.MetaValueProof], "model=%s metadata=%+v", model, edge.Meta)
			require.Equal(t, true, edge.Meta[basetypes.MetaIndependentReturn])
		}
	}
	if !found {
		for _, edge := range edges {
			if edge.SourceFile != target.FilePath || edge.Line < target.StartLine-1 || edge.Line > target.StartLine || edge.Kind != basetypes.EdgeCalls {
				continue
			}
			callee, err := graph_store.ReadNodeStrict(t.Context(), store, edge.To)
			require.NoError(t, err)
			identity := edge.TargetIdentity()
			if callee != nil {
				identity = callee.IdentityTarget()
			}
			t.Logf("producer or consumer at %d:%d (%s): %s %s %s %s receiver=%v", edge.Line, edge.SourceCol, edge.To, identity.Language, identity.PkgName, identity.TypeName, identity.SymbolName(), basetypes.CallReceiverContentValues(edge.Meta))
		}
	}
	require.True(t, found, "missing native consumer result: %s/%s; result bindings: %v", model, target.Name, bindings)
}

// checkHTTPPartialFieldModel requires declared fields without upgrading an unknown request result.
func checkHTTPPartialFieldModel(t *testing.T, store graph_store.Store, model, field string) {
	found := false
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		if edge.Meta[basetypes.MetaContentModel] != model {
			continue
		}
		found = true
		require.Equal(t, basetypes.EdgeValueFlow, edge.Kind)
		key, _ := edge.Meta[basetypes.MetaContainerKey].(string)
		if path, _ := edge.Meta[basetypes.MetaFieldPath].(string); path != "" {
			require.Equal(t, field, path)
		} else {
			require.Equal(t, basetypes.ValueKey{Kind: basetypes.ValueKeyString, Value: field}, basetypes.ValueKeyFromIdentity(key))
		}
		require.Equal(t, basetypes.ValueProofVerified, edge.Meta[basetypes.MetaValueProof])
		require.NotEqual(t, true, edge.Meta[basetypes.MetaIndependentReturn])
	}
	require.True(t, found, "declared response field was not modeled: %s", model)
}

// checkHTTPFieldCandidate requires the original field operation gap after a modeled decoder.
func checkHTTPFieldCandidate(t *testing.T, engine *traverse.Engine, source, target *basetypes.Node) {
	for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
		request := graphquery.QueryRequest{Starts: []string{source.ID}, Targets: []string{target.ID}, Direction: direction,
			Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true, Scope: querypolicy.GraphScope{ScopeID: source.ScopeID}}}
		if direction == querypolicy.DirectionReverse {
			request.Starts, request.Targets = request.Targets, request.Starts
		}
		result, err := engine.QueryContext(t.Context(), request)
		require.NoError(t, err)
		logHTTPPairObservation(t, httpPairEndpoints{source: source, target: target, direction: direction}, httpPairExpectation{reachable: true, proof: basetypes.ValueProofCandidate}, result)
		require.False(t, result.Truncated)
		require.NotEmpty(t, result.Paths)
		for _, path := range result.Paths {
			require.Equal(t, basetypes.ValueProofCandidate, path.ValueProof)
		}
		found := false
		for _, gap := range result.Gaps {
			if gap.Code != basetypes.GapValueDefinitionMissing {
				continue
			}
			found = true
			require.Nil(t, gap.Diagnostic, "compact gaps do not fabricate per-operation source diagnostics")
			require.NotEmpty(t, gap.BreakpointNodeID)
		}
		require.True(t, found, "decoded dynamic field must retain its own missing-definition diagnostic")
	}
}

// checkHTTPModeledFieldToBuffer follows the actual modeled field read into an unknown buffer write.
func checkHTTPModeledFieldToBuffer(t *testing.T, store graph_store.Store, engine *traverse.Engine, target *basetypes.Node, model string) {
	t.Helper()
	edges := graph_testutil.AllEdges(t, t.Context(), store)
	owner, _ := target.Meta[basetypes.MetaCallerCallable].(string)
	for _, edge := range edges {
		if edge.Kind == basetypes.EdgeMemberOf && edge.From == target.ID {
			owner = edge.To
		}
	}
	require.NotEmpty(t, owner)
	for _, edge := range edges {
		if edge.Kind != basetypes.EdgeValueFlow || edge.Meta[basetypes.MetaContentModel] != model || edge.Meta[basetypes.MetaCallerCallable] != owner || edge.SourceFile != target.FilePath {
			continue
		}
		source, err := store.GetNodeContext(t.Context(), edge.To)
		require.NoError(t, err)
		require.NotNil(t, source)
		checkHTTPLanguagePair(t, engine, source, target, true)
		return
	}
	t.Fatalf("missing modeled field read %s in %s", model, owner)
}

// checkHTTPStreamExternalSource keeps the external content source through unknown stream operations.
func checkHTTPStreamExternalSource(t *testing.T, store graph_store.Store, engine *traverse.Engine, target *basetypes.Node, model string) {
	t.Helper()
	edges := graph_testutil.AllEdges(t, t.Context(), store)
	owner, _ := target.Meta[basetypes.MetaCallerCallable].(string)
	for _, edge := range edges {
		if edge.Kind == basetypes.EdgeMemberOf && edge.From == target.ID {
			owner = edge.To
		}
	}
	require.NotEmpty(t, owner)
	var source string
	for _, edge := range edges {
		if edge.Kind == basetypes.EdgeReturnsTo && edge.Meta[basetypes.MetaContentModel] == model && edge.Meta[basetypes.MetaIndependentReturn] == true && edge.Meta[basetypes.MetaCallerCallable] == owner && edge.SourceFile == target.FilePath {
			source = edge.From
			break
		}
	}
	require.NotEmpty(t, source)
	for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
		request := graphquery.QueryRequest{Starts: []string{source}, Targets: []string{target.ID}, Direction: direction,
			Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true, Scope: querypolicy.GraphScope{ScopeID: target.ScopeID}, SourceReturnIndexes: map[string][]int{source: {0}}}}
		if direction == querypolicy.DirectionReverse {
			request.Starts, request.Targets = request.Targets, request.Starts
		}
		result, err := engine.QueryContext(t.Context(), request)
		require.NoError(t, err)
		require.False(t, result.Truncated)
		require.NotEmpty(t, result.Paths, "%s/%s", model, direction)
		for _, path := range result.Paths {
			require.Equal(t, basetypes.ValueProofCandidate, path.ValueProof)
		}
		located := false
		for _, gap := range result.Gaps {
			if gap.Code == basetypes.GapOpaqueValueFlow && gap.Diagnostic != nil {
				located = located || gap.Diagnostic.FilePath == target.FilePath && gap.Diagnostic.Symbol == owner && gap.Diagnostic.Line > 0 && gap.Diagnostic.Column > 0
				continue
			}
			located = located || gap.Code == basetypes.GapValueDefinitionMissing && gap.Diagnostic == nil && gap.BreakpointNodeID != ""
		}
		require.True(t, located, "stream uncertainty must retain a compact, anchored gap")
	}
}

// checkHTTPExactClient preserves explicit callable-return sources after excluding URL-to-body shortcuts.
func checkHTTPExactClient(t *testing.T, store graph_store.Store, engine *traverse.Engine, target *basetypes.Node, model string) {
	edges := graph_testutil.AllEdges(t, t.Context(), store)
	owner, _ := target.Meta[basetypes.MetaCallerCallable].(string)
	for _, edge := range edges {
		if edge.Kind == basetypes.EdgeMemberOf && edge.From == target.ID {
			owner = edge.To
		}
	}
	require.NotEmpty(t, owner, "missing actual consumer owner: %s", target.Name)
	var source string
	for _, edge := range edges {
		if edge.Kind == basetypes.EdgeReturnsTo && edge.Meta[basetypes.MetaContentModel] == model && edge.Meta[basetypes.MetaIndependentReturn] == true && edge.Meta[basetypes.MetaCallerCallable] == owner && edge.SourceFile == target.FilePath {
			source = edge.From
			break
		}
	}
	require.NotEmpty(t, source, "missing exact model %s", model)
	sourceNode, err := store.GetNodeContext(t.Context(), source)
	require.NoError(t, err)
	require.NotNil(t, sourceNode)
	for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
		request := graphquery.QueryRequest{Starts: []string{source}, Targets: []string{target.ID}, Direction: direction,
			Policy: querypolicy.Policy{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true, Scope: querypolicy.GraphScope{ScopeID: target.ScopeID}, SourceReturnIndexes: map[string][]int{source: {0}}}}
		if direction == querypolicy.DirectionReverse {
			request.Starts, request.Targets = request.Targets, request.Starts
		}
		result, err := engine.QueryContext(t.Context(), request)
		require.NoError(t, err)
		logHTTPPairObservation(t, httpPairEndpoints{source: sourceNode, target: target, direction: direction}, httpPairExpectation{reachable: true, proof: basetypes.ValueProofVerified, anyVerified: true}, result)
		require.False(t, result.Truncated)
		require.NotEmpty(t, result.Paths, "%s/%s", model, direction)
		verified := false
		for _, path := range result.Paths {
			verified = verified || path.ValueProof == basetypes.ValueProofVerified
		}
		require.True(t, verified, "modeled content chain still has an opaque operation: %s/%s", model, direction)
	}
}
