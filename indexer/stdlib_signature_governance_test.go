package indexer_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/callshape"
)

// TestStdlibSignaturesSurviveNativeIndexAndReopen gates exact admission, actual content and public metadata.
// These small deterministic integration cases remain enabled in short mode as correctness gates.
func TestStdlibSignaturesSurviveNativeIndexAndReopen(t *testing.T) {
	for _, language := range []string{"java", "go", "python"} {
		for _, backend := range []string{"memory", "sqlite"} {
			t.Run(language+"/"+backend, func(t *testing.T) {
				root, err := testfixture.Path("others/system-call-governance/" + language)
				require.NoError(t, err)
				store, reopen := callableParameterStore(t, backend)
				idx := newStdlibNativeIndexer(t, store)
				indexed, err := idx.IndexCtx(t.Context(), root)
				require.NoError(t, err)
				require.Empty(t, indexed.FailedFiles)
				check := func() {
					service, err := queryserv.NewService(store)
					require.NoError(t, err)
					type callCheck struct {
						symbol, target string
						signatures     int
					}
					var checks []callCheck
					models := map[string]map[string][]string{}
					switch language {
					case "java":
						checks = []callCheck{{"governAppendSlice", "java.lang.StringBuilder.append", 13},
							{"governPaths", "java.nio.file.Paths.get", 2}, {"governPathsEmpty", "", 0},
							{"governAppendGap", "", 0}, {"governExec", "java.lang.Runtime.exec", 6}, {"governExecOverflow", "", 0}}
						checks = append(checks, callCheck{"governRuntimeInvalid", "", 0})
						checks = append(checks, callCheck{"governRuntimeShadow", "", 0}, callCheck{"governPathsShadow", "", 0})
						models["governAppendSlice"] = map[string][]string{"java.stringbuilder.append": {"suffix"}}
						models["governPaths"] = map[string][]string{"java.paths.get": {"suffix"}}
						models["governBuilderText"] = map[string][]string{"java.stringbuilder.append": {"suffix"}, "java.stringbuilder.tostring": {}}
						models["governPartialWrite"] = map[string][]string{"java.stringbuilder.append": {"seed", "suffix"}, "java.stringbuilder.tostring": {}}
						for _, name := range []string{"governReturnedReceiver", "governChainedReceiver", "governIndependentReceiver", "governBeforeMutation"} {
							models[name] = map[string][]string{"java.stringbuilder.append": {"suffix"}, "java.stringbuilder.tostring": {}}
						}
					case "go":
						checks = []callCheck{{"governClean", "path/filepath.Clean", 0}, {"governJoin", "path/filepath.Join", 0}}
						checks = append(checks, callCheck{"governJoinExpanded", "path/filepath.Join", 0}, callCheck{"governJoinWrongElement", "", 0}, callCheck{"governJoinUnexpanded", "", 0}, callCheck{"governJoinWrongExpansion", "", 0})
						models["governClean"] = map[string][]string{"go.filepath.clean": {"value"}}
						models["governJoin"] = map[string][]string{"go.filepath.join": {"base", "value"}}
					case "python":
						checks = []callCheck{{"governJoin", "os.path.join", 2}}
						checks = append(checks, callCheck{"governJoinExpanded", "os.path.join", 2}, callCheck{"governJoinMixed", "", 0}, callCheck{"governJoinUnknown", "os.path.join", 2})
						checks = append(checks, callCheck{"governJoinPrefixInvalid", "", 0}, callCheck{"governJoinUnknownBeforeLiteral", "os.path.join", 2})
						models["governJoin"] = map[string][]string{"python.ospath.join": {"base", "value"}}
						models["governJoinExpanded"] = map[string][]string{"python.ospath.join": {"base", "value"}}
					}
					for _, check := range checks {
						result, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: check.symbol, Depth: 1})
						require.NoError(t, err)
						if check.target == "" {
							require.Len(t, result.Boundaries, 1, check.symbol)
							require.Empty(t, result.Nodes, check.symbol)
							continue
						}
						require.Empty(t, result.Boundaries, check.symbol)
						require.Len(t, result.Nodes, 1, check.symbol)
						require.Equal(t, check.target, result.Nodes[0].QualName)
						if check.signatures > 0 {
							var signatures []callshape.Signature
							wire, ok := result.Nodes[0].Meta[basetypes.MetaCallableSignatures].(string)
							require.True(t, ok, check.symbol)
							require.NoError(t, json.Unmarshal([]byte(wire), &signatures))
							require.Len(t, signatures, check.signatures)
							for _, signature := range signatures {
								require.NotNil(t, signature.ArgCount)
								require.Nil(t, signature.ContentModel)
							}
						}
					}
					nodes := graph_testutil.AllNodes(t, t.Context(), store)
					if language == "java" {
						result, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: "governRuntimeChain", Depth: 1})
						require.NoError(t, err)
						require.Empty(t, result.Boundaries)
						var targets []string
						for _, node := range result.Nodes {
							targets = append(targets, node.QualName)
						}
						require.ElementsMatch(t, []string{"java.lang.Runtime.getRuntime", "java.lang.Runtime.exec"}, targets)
					}
					if language == "python" {
						prefix, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: "governJoinPrefixBytes", Depth: 1})
						require.NoError(t, err)
						require.Empty(t, prefix.Boundaries)
						var names []string
						for _, node := range prefix.Nodes {
							names = append(names, node.TypeName+"."+node.Name)
						}
						require.Contains(t, names, "bytes.decode", "known prefix must survive an unknown trailing expansion")
						result, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: "governJoinBytesDecode", Depth: 1})
						require.NoError(t, err)
						require.Empty(t, result.Boundaries)
						var decoded bool
						for _, node := range result.Nodes {
							decoded = decoded || node.Name == "decode" && node.TypeName == "bytes"
						}
						require.True(t, decoded, "selected variadic return type must reach the producing-call factory consumer")
					}
					edges := graph_testutil.AllEdges(t, t.Context(), store)
					byID := httpNodesByID(nodes)
					if language == "go" {
						assertStdlibExpansionCandidates(t, store, "governJoinExpanded", "parts")
					}
					if language == "python" {
						assertStdlibExpansionCandidates(t, store, "governJoinPrefixBytes", "args")
					}
					for ownerName, expected := range models {
						owner := ""
						for _, node := range nodes {
							if node.Name == ownerName && basetypes.IsCallableNodeKind(node.Kind) {
								owner = node.ID
							}
						}
						require.NotEmpty(t, owner, ownerName)
						for model, names := range expected {
							seen := map[string]bool{}
							found := false
							for _, edge := range edges {
								if edge.Kind != basetypes.EdgeValueFlow || edge.Meta[basetypes.MetaCallerCallable] != owner || edge.Meta[basetypes.MetaContentModel] != model {
									continue
								}
								require.NotEmpty(t, edge.Meta[basetypes.MetaCallSiteID])
								require.NotEmpty(t, edge.Meta[basetypes.MetaOccurrenceID])
								seen[graphSourceIdentity(byID, edge).SymbolName()] = true
								found = true
							}
							require.True(t, found, "%s missing %s", ownerName, model)
							for _, name := range names {
								require.True(t, seen[name], "%s missing input %s for %s; observed %v", ownerName, name, model, seen)
							}
						}
						if language == "java" && ownerName != "governAppendSlice" && ownerName != "governPaths" {
							sourceNames := []string{"suffix"}
							if ownerName == "governPartialWrite" {
								sourceNames = append(sourceNames, "seed")
							}
							for _, sourceName := range sourceNames {
								var source string
								for _, edge := range edges {
									if edge.Kind == basetypes.EdgeValueFlow && edge.Meta[basetypes.MetaCallerCallable] == owner && edge.Meta[basetypes.MetaContentModel] == "java.stringbuilder.append" && graphSourceIdentity(byID, edge).SymbolName() == sourceName {
										source = edge.From
									}
								}
								require.NotEmpty(t, source)
								require.NotNil(t, byID[source])
								require.Equal(t, basetypes.KindParam, byID[source].Kind)
								flow, err := service.QueryFlowPaths(t.Context(), toolscontract.FlowPathRequest{SourceIDs: []string{source}, TargetIDs: []string{owner},
									FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint, MaxDepth: 12, Limit: 20, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeValueFlow}}})
								require.NoError(t, err)
								var connected bool
								for _, path := range flow.Paths {
									var appendModel, toStringModel bool
									for _, edge := range path.Edges {
										appendModel = appendModel || edge.Meta[basetypes.MetaContentModel] == "java.stringbuilder.append"
										toStringModel = toStringModel || edge.Meta[basetypes.MetaContentModel] == "java.stringbuilder.tostring"
									}
									connected = connected || appendModel && toStringModel
								}
								wantConnected := ownerName != "governIndependentReceiver" && ownerName != "governBeforeMutation"
								require.Equal(t, wantConnected, connected, "%s receiver content must respect aliases, object identity and evaluation order", ownerName)
							}
						}
					}
				}
				check()
				require.NoError(t, idx.Close())
				store = reopen()
				check()
			})
		}
	}
}
