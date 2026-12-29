package indexer_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/callshape"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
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
				options := pipeline.FullValueFlowOptions()
				cfg := indexer.DefaultConfig()
				cfg.CrashIsolation, cfg.EnableSemanticPhase, cfg.EnableGoAnalysis, cfg.EnableStdlibCallableFallback = false, false, false, false
				cfg.MaxWorkers, cfg.ParserOptions = 1, options
				registry := tsmgr.NewRegistry()
				registry.RegisterAllWithOptions(options)
				idx, err := indexer.New(store, registry, cfg, nil)
				require.NoError(t, err)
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
							{"governAppendGap", "", 0}, {"governExec", "java.lang.Runtime.exec", 6}, {"governExecOverflow", "", 0}}
						models["governAppendSlice"] = map[string][]string{"java.stringbuilder.append": {"suffix"}}
						models["governBuilderText"] = map[string][]string{"java.stringbuilder.append": {"suffix"}, "java.stringbuilder.tostring": {}}
					case "go":
						checks = []callCheck{{"governClean", "path/filepath.Clean", 0}, {"governJoin", "path/filepath.Join", 0}}
						models["governClean"] = map[string][]string{"go.filepath.clean": {"value"}}
						models["governJoin"] = map[string][]string{"go.filepath.join": {"base", "value"}}
					case "python":
						checks = []callCheck{{"governJoin", "os.path.join", 2}}
						models["governJoin"] = map[string][]string{"python.ospath.join": {"base", "value"}}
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
					edges := graph_testutil.AllEdges(t, t.Context(), store)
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
								seen[basetypes.ToNodeFromID(edge.From).Name] = true
								found = true
							}
							require.True(t, found, "%s missing %s", ownerName, model)
							for _, name := range names {
								require.True(t, seen[name], "%s missing input %s for %s; observed %v", ownerName, name, model, seen)
							}
						}
						if ownerName == "governBuilderText" {
							var source string
							for _, edge := range edges {
								if edge.Kind == basetypes.EdgeValueFlow && edge.Meta[basetypes.MetaCallerCallable] == owner && edge.Meta[basetypes.MetaContentModel] == "java.stringbuilder.append" && basetypes.ToNodeFromID(edge.From).Name == "suffix" {
									source = edge.From
								}
							}
							require.NotEmpty(t, source)
							require.Equal(t, basetypes.KindParam, basetypes.ToNodeFromID(source).NodeKind)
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
							require.True(t, connected, "actual input must reach the final return through receiver mutation and consumption")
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
