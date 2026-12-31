package indexer_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
)

// newStdlibNativeIndexer uses production full-flow extraction without compiler or model assistance.
func newStdlibNativeIndexer(t *testing.T, store graph_store.Store) *indexer.Indexer {
	t.Helper()
	options := pipeline.FullValueFlowOptions()
	cfg := indexer.DefaultConfig()
	cfg.CrashIsolation, cfg.EnableSemanticPhase, cfg.EnableGoAnalysis, cfg.EnableStdlibCallableFallback = false, false, false, false
	cfg.MaxWorkers, cfg.ParserOptions = 1, options
	registry := tsmgr.NewRegistry()
	registry.RegisterAllWithOptions(options)
	idx, err := indexer.New(store, registry, cfg, nil)
	require.NoError(t, err)
	return idx
}

// assertStdlibExpansionCandidates separates static return-type evidence from complete content proof.
func assertStdlibExpansionCandidates(t *testing.T, store graph_store.Store, ownerName, sourceName string) {
	t.Helper()
	var owner, source string
	nodes := graph_testutil.AllNodes(t, t.Context(), store)
	byID := httpNodesByID(nodes)
	for _, node := range nodes {
		if node.Name == ownerName && basetypes.IsCallableNodeKind(node.Kind) {
			owner = node.ID
		}
	}
	require.NotEmpty(t, owner)
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		if edge.Kind == basetypes.EdgeArgOf && edge.Meta[basetypes.MetaCallerCallable] == owner && graphSourceIdentity(byID, edge).SymbolName() == sourceName {
			source = edge.From
		}
		name := graphSourceIdentity(byID, edge).SymbolName()
		if edge.Kind == basetypes.EdgeReturnsTo && edge.Meta[basetypes.MetaCallerCallable] == owner && (name == "Join" || name == "join") {
			require.NotEqual(t, true, edge.Meta[basetypes.MetaIndependentReturn])
		}
	}
	require.NotEmpty(t, source)
	service, err := queryserv.NewService(store)
	require.NoError(t, err)
	flow, err := service.QueryFlowPaths(t.Context(), toolscontract.FlowPathRequest{SourceIDs: []string{source}, TargetIDs: []string{owner},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint, IncludePotentialCandidates: true, MaxDepth: 20, Limit: 32, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeValueFlow}}})
	require.NoError(t, err)
	require.NotEmpty(t, flow.Paths)
	var candidate bool
	for _, path := range flow.Paths {
		for _, edge := range path.Edges {
			candidate = candidate || edge.Meta[basetypes.MetaValueProof] == basetypes.ValueProofCandidate
		}
	}
	require.True(t, candidate, "unknown expansion must retain a possible source-to-result path")
}

// graphSourceIdentity uses the stored node or the structured source of a virtual edge.
func graphSourceIdentity(nodes map[string]*basetypes.Node, edge *basetypes.Edge) basetypes.ToNode {
	if node := nodes[edge.From]; node != nil {
		return node.IdentityTarget()
	}
	if source, ok := edge.UnresolvedSourceInfo(); ok {
		return source
	}
	return basetypes.ToNodeFromID(edge.From)
}

// TestStdlibPrefixReplacement removes stale return-type decisions after a literal prefix changes.
func TestStdlibPrefixReplacement(t *testing.T) {
	fixture, err := testfixture.Path("others/system-call-governance/python/service.py")
	require.NoError(t, err)
	data, err := os.ReadFile(fixture)
	require.NoError(t, err)
	changed := strings.Replace(string(data), `os.path.join(b"public", *args)`, `os.path.join(42, *args)`, 1)
	require.NotEqual(t, string(data), changed)
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			root := t.TempDir()
			file := filepath.Join(root, "service.py")
			require.NoError(t, os.WriteFile(file, data, 0600))
			store, reopen := callableParameterStore(t, backend)
			idx := newStdlibNativeIndexer(t, store)
			indexed, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles)
			check := func(valid bool) {
				service, err := queryserv.NewService(store)
				require.NoError(t, err)
				result, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: "governJoinPrefixBytes", Depth: 1})
				require.NoError(t, err)
				if !valid {
					require.Empty(t, result.Nodes)
					require.Len(t, result.Boundaries, 2)
					return
				}
				require.Empty(t, result.Boundaries)
				var targets []string
				for _, node := range result.Nodes {
					targets = append(targets, node.QualName)
				}
				require.ElementsMatch(t, []string{"os.path.join", "bytes.decode"}, targets)
			}
			check(true)
			for _, step := range []struct {
				content string
				valid   bool
			}{{changed, false}, {string(data), true}} {
				require.NoError(t, os.WriteFile(file, []byte(step.content), 0600))
				updated, err := idx.ReindexFilesContext(t.Context(), root, []string{filepath.Base(file)})
				require.NoError(t, err)
				require.Empty(t, updated.FailedFiles)
				check(step.valid)
			}
			require.NoError(t, idx.Close())
			store = reopen()
			check(true)
		})
	}
}

// TestStdlibObservedCommonsCLIPathChain replays the original repository file without replacing unrelated boundaries.
func TestStdlibObservedCommonsCLIPathChain(t *testing.T) {
	fixture, err := testfixture.Path("others/lexical-real-projects/commons-cli/src/test/java/org/apache/commons/cli/TypeHandlerTest.java")
	require.NoError(t, err)
	data, err := os.ReadFile(fixture)
	require.NoError(t, err)
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			root := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(root, "TypeHandlerTest.java"), data, 0600))
			store, reopen := callableParameterStore(t, backend)
			idx := newStdlibNativeIndexer(t, store)
			indexed, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles)
			check := func() {
				service, err := queryserv.NewService(store)
				require.NoError(t, err)
				result, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: "testCreateURL", Depth: 1})
				require.NoError(t, err)
				var targets []string
				for _, node := range result.Nodes {
					targets = append(targets, node.QualName)
				}
				for _, target := range []string{"java.nio.file.Paths.get", "java.nio.file.Path.toAbsolutePath", "java.nio.file.Path.toUri", "java.net.URI.toURL", "java.net.URL.toString"} {
					require.Contains(t, targets, target)
				}
				var remaining []string
				for _, boundary := range result.Boundaries {
					remaining = append(remaining, boundary.CallName)
				}
				require.ElementsMatch(t, []string{"createURL", "assertEquals"}, remaining)
				// Unindexed application and dependency declarations retain their own boundaries.
				t.Logf("original file: resolved=%d remaining_boundaries=%v", len(result.Nodes), remaining)
			}
			check()
			require.NoError(t, idx.Close())
			store = reopen()
			check()
		})
	}
}
