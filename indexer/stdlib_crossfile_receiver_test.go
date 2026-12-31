package indexer_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestStdlibCrossfileReceiverFlow gates actual returned aliases, partial writes and pre-mutation snapshots.
// This deterministic native regression remains enabled in short mode as a core correctness gate.
func TestStdlibCrossfileReceiverFlow(t *testing.T) {
	fixtureRoot, err := testfixture.Path("others/stdlib-receiver-crossfile")
	require.NoError(t, err)
	files := map[string][]byte{}
	for _, name := range []string{"BuilderRelay.java", "BuilderCases.java"} {
		data, err := os.ReadFile(filepath.Join(fixtureRoot, name))
		require.NoError(t, err)
		files[name] = data
	}
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			root := t.TempDir()
			for name, data := range files {
				require.NoError(t, os.WriteFile(filepath.Join(root, name), data, 0600))
			}
			store, reopen := callableParameterStore(t, backend)
			idx := newStdlibNativeIndexer(t, store)
			indexed, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles)
			check := func(stage string, identity, indirect bool) {
				t.Run(stage, func(t *testing.T) {
					nodes := graph_testutil.AllNodes(t, t.Context(), store)
					service, err := queryserv.NewService(store)
					require.NoError(t, err)
					contentObserved := false
					for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
						if edge.Kind != basetypes.EdgeCalls || basetypes.ToNodeFromID(edge.From).Name != "crossDelete" || basetypes.ToNodeFromID(edge.To).SymbolName() != "toString" {
							continue
						}
						contentObserved = true
						require.Len(t, basetypes.CallReceiverValues(edge.Meta), 1)
						content := basetypes.CallReceiverContentValues(edge.Meta)
						require.Greater(t, len(content), 1, "pre-call content must survive replacement and reopen")
						for _, value := range content {
							require.Equal(t, basetypes.ToNodeFromID(edge.From).ScopeID, basetypes.ToNodeFromID(value).ScopeID)
						}
					}
					require.True(t, contentObserved)
					for _, operation := range []string{"invalidSearchArity", "invalidDeleteArity", "projectSearch"} {
						calls, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: operation, Depth: 1})
						require.NoError(t, err)
						for _, node := range calls.Nodes {
							require.NotEqual(t, "java.lang.StringBuilder.indexOf", node.QualName)
							require.NotEqual(t, "java.lang.StringBuilder.deleteCharAt", node.QualName)
						}
						if operation == "projectSearch" {
							require.Len(t, calls.Nodes, 1)
							require.Equal(t, "BuilderCases.java", calls.Nodes[0].FilePath)
						} else {
							require.NotEmpty(t, calls.Boundaries)
						}
					}
					for _, tc := range []struct {
						owner, source string
						connected     bool
					}{
						{"crossFieldCallReturn", "fieldCallSuffix", true},
						{"crossArrayCallReturn", "arrayCallSuffix", true},
						{"crossFieldCallFresh", "freshCallSuffix", false},
						{"crossFieldRebound", "fieldReboundSuffix", false},
						{"crossSearch", "searchSeed", true},
						{"crossSearch", "searchNeedle", true},
						{"crossSearch", "searchOffset", true},
						{"crossDelete", "deleteSeed", true},
						{"crossDelete", "deleteIndex", true},
						{"crossConditionalFieldReturn", "fieldChoiceSuffix", true},
						{"crossLoopFieldReturn", "fieldLoopSuffix", true},
						{"crossArrayFresh", "arrayFreshSuffix", false},
						{"crossFieldOther", "otherFieldSuffix", false},
						{"crossFieldReturn", "fieldSuffix", true},
						{"crossFieldFresh", "fieldFreshSuffix", false},
						{"crossArrayReturn", "arraySuffix", true},
						{"crossArrayOther", "arrayOtherSuffix", false},
						{"crossConditionalReturn", "conditionalSuffix", true},
						{"crossLoopReturn", "loopSuffix", true},
						{"crossReboundReturn", "reboundSuffix", false},
						{"crossLocalReturn", "localSuffix", true},
						{"crossRelayReturn", "relaySuffix", true},
						{"crossLocalFresh", "localFreshSuffix", false},
						{"crossReturned", "crossSuffix", true},
						{"crossMutation", "mutateSuffix", true},
						{"crossFresh", "freshSuffix", false},
						{"crossBefore", "beforeSuffix", false},
						{"crossPartial", "partialSeed", true},
						{"crossPartial", "partialChars", true},
						{"crossPartial", "partialStart", false},
						{"crossPartial", "partialCount", false},
						{"crossHelperPartial", "helperChars", true},
						{"crossHelperPartial", "helperStart", false},
						{"crossHelperPartial", "helperCount", false},
						{"crossDeepAlias", "deepSuffix", true},
						{"crossOtherCall", "otherSuffix", false},
						{"crossAliasBefore", "snapshotSuffix", false},
						{"crossCopy", "copySuffix", false},
					} {
						if !identity && (tc.owner == "crossReturned" || tc.owner == "crossDeepAlias" || tc.owner == "crossFieldCallReturn" || tc.owner == "crossArrayCallReturn" || tc.owner == "crossPartial" && tc.source == "partialChars") {
							tc.connected = false
						}
						if !indirect && (tc.owner == "crossLocalReturn" || tc.owner == "crossRelayReturn") {
							tc.connected = false
						}
						t.Run(tc.owner+"/"+tc.source, func(t *testing.T) {
							var owner, source string
							for _, node := range nodes {
								if node.Name == tc.owner && basetypes.IsCallableNodeKind(node.Kind) {
									owner = node.ID
								}
								if node.Name == tc.source && node.Kind == basetypes.KindParam {
									source = node.ID
								}
							}
							require.NotEmpty(t, owner)
							require.NotEmpty(t, source)
							result, err := service.QueryFlowPaths(t.Context(), toolscontract.FlowPathRequest{SourceIDs: []string{source}, TargetIDs: []string{owner},
								FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true, MaxDepth: 24, Limit: 64}})
							require.NoError(t, err)
							require.Equal(t, tc.connected, len(result.Paths) > 0, "%s/%s: gaps=%v", tc.owner, tc.source, result.Gaps)
							if !tc.connected {
								return
							}
							if tc.source == "deleteIndex" {
								for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
									if edge.From == source {
										require.NotEqual(t, "java.stringbuilder.deletecharat", edge.Meta[basetypes.MetaContentModel])
									}
								}
							}
							searchModel := false
							for _, path := range result.Paths {
								candidate := false
								for _, edge := range path.Edges {
									candidate = candidate || edge.Meta[basetypes.MetaValueProof] == basetypes.ValueProofCandidate
									searchModel = searchModel || edge.Meta[basetypes.MetaContentModel] == "java.stringbuilder.indexof"
								}
								if tc.owner != "crossSearch" {
									require.True(t, candidate, "cross-file alias dependencies cannot establish verified content")
								}
							}
							if tc.owner == "crossSearch" {
								require.True(t, searchModel, "search dependencies must retain the actual declared model")
							}
						})
					}
				})
			}
			check("indexed", true, true)
			original := string(files["BuilderRelay.java"])
			fresh := strings.Replace(original, "identity(StringBuilder builder) { return builder; }", "identity(StringBuilder builder) { return new StringBuilder(); }", 1)
			require.NotEqual(t, original, fresh)
			for _, tc := range []struct {
				stage, source      string
				identity, indirect bool
			}{{"fresh_replacement", fresh, false, true},
				{"indirect_fresh_replacement", strings.ReplaceAll(original, "StringBuilder local = builder;", "StringBuilder local = new StringBuilder();"), true, false},
				{"restored", original, true, true}} {
				require.NoError(t, os.WriteFile(filepath.Join(root, "BuilderRelay.java"), []byte(tc.source), 0600))
				updated, err := idx.ReindexFilesContext(t.Context(), root, []string{"BuilderRelay.java"})
				require.NoError(t, err)
				require.Empty(t, updated.FailedFiles)
				check(tc.stage, tc.identity, tc.indirect)
			}
			require.NoError(t, idx.Close())
			store = reopen()
			check("reopened", true, true)
		})
	}
}
