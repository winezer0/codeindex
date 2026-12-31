package identity_test

import (
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/internal/identity"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/codeindex/tools/queryserv"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
	"github.com/winezer0/codeindex/tools/queryprojection"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/cpp"
	"github.com/winezer0/parser/languages/csharp"
	"github.com/winezer0/parser/languages/javascript"
	"github.com/winezer0/parser/languages/python"
	"github.com/winezer0/parser/languages/rust"
	"github.com/winezer0/parser/languages/typescript"
	"github.com/winezer0/parser/pipeline"
)

// TestNativeParserAsyncProjection carries real native facts through Memory and reopened SQLite.
func TestNativeParserAsyncProjection(t *testing.T) {
	for _, test := range []struct {
		name, file, source string
		extractor          basetypes.Extractor
		pending            chainfuncsflow.Transition
	}{
		{"python", "calls.py", "async def exact():\n    pass\nasync def caller():\n    await exact()\n    exact()\n", python.NewPythonExtractor(), ""},
		{"javascript", "calls.js", "async function exact() {} async function caller() { await exact(); exact(); }", javascript.NewJavaScriptExtractor(), chainfuncsflow.TransitionAsyncCall},
		{"typescript", "calls.ts", "async function exact() {} async function caller() { await exact(); exact(); }", typescript.NewTypeScriptExtractor(), chainfuncsflow.TransitionAsyncCall},
		{"rust", "calls.rs", "async fn exact() {} async fn caller() { exact().await; exact(); }", rust.NewRustExtractor(), ""},
		{"cpp", "calls.cpp", "Task exact() { co_return; } Task caller() { co_await exact(); exact(); }", cpp.NewCppExtractor(), ""},
		{"csharp", "calls.cs", "class C { async Task exact() {} async Task caller() { await exact(); exact(); } }", csharp.NewCSharpExtractor(), chainfuncsflow.TransitionAsyncCall},
	} {
		t.Run(test.name, func(t *testing.T) {
			scopeID, err := scope.BuildScopeID("async-workspace", "async-repo", "async-project")
			require.NoError(t, err)
			root := &basetypes.Node{WorkspaceID: "async-workspace", RepoPrefix: "async-repo", ProjectID: "async-project", ScopeID: scopeID}
			pc := &basetypes.ParserContext{Workspace: &basetypes.WorkspaceContext{WorkspaceID: root.WorkspaceID, RepoPrefix: root.RepoPrefix, ProjectID: root.ProjectID, ScopeID: root.ScopeID}}
			result, err := test.extractor.Extract(test.file, []byte(test.source), pc)
			require.NoError(t, err)
			if tree, ok := result.Tree.(*pipeline.ParseTree); ok {
				defer tree.Close()
			}
			var nodes []*basetypes.Node
			var calls []*basetypes.Edge
			callables := make(map[string]*basetypes.Node)
			for _, node := range result.Nodes {
				if basetypes.IsCallableNodeKind(node.Kind) {
					require.NoError(t, (identity.IndexContext{WorkspaceID: root.WorkspaceID, RepoPrefix: root.RepoPrefix, ProjectID: root.ProjectID, ScopeID: root.ScopeID}).ApplyNode(node))
					nodes = append(nodes, node)
					callables[node.ID] = node
				}
			}
			for _, edge := range result.Edges {
				if target := callables[edge.To]; edge.Kind == basetypes.EdgeCalls && target != nil && target.Name == "exact" {
					calls = append(calls, edge)
				}
			}
			require.Len(t, calls, 2)
			for _, sqlite := range []bool{false, true} {
				s := nativeAsyncService(t, sqlite, nodes, calls)
				keys := map[bool]string{}
				for _, call := range calls {
					awaited := call.Meta[basetypes.MetaCallResultAwaited] == true
					facts, err := s.QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: toolscontract.GraphPath{NodeIDs: []string{call.From, call.To}, Edges: []toolscontract.EdgeInfo{queryprojection.EdgeInfoFromEdge(call)}}})
					require.NoError(t, err)
					want := test.pending
					if awaited {
						want = chainfuncsflow.TransitionAwait
					}
					require.Equal(t, want, facts.Chain.Edges[0].Transition)
					if want == "" {
						require.NotEmpty(t, facts.ProjectionFailure)
						continue
					}
					flow, ok := chainfuncsflow.Project(facts.Chain)
					require.True(t, ok)
					keys[awaited] = flow.Key(true)
				}
				if test.pending != "" {
					require.NotEmpty(t, keys[true])
					require.NotEmpty(t, keys[false])
					require.NotEqual(t, keys[true], keys[false])
				}
			}
		})
	}
}

// nativeAsyncService validates production-materialized identities across persistence and reopening.
func nativeAsyncService(t *testing.T, sqlite bool, nodes []*basetypes.Node, edges []*basetypes.Edge) *queryserv.Service {
	t.Helper()
	var store graph_store.Store = graph_memory.New()
	if sqlite {
		path := filepath.Join(t.TempDir(), "native.sqlite")
		first, err := graph_sqlite.Open(path)
		require.NoError(t, err)
		require.NoError(t, first.AddBatchContext(t.Context(), nodes, edges))
		root := nodes[0]
		require.NoError(t, first.SetRepoIndexStateContext(t.Context(), graph_store.RepoIndexState{ScopeID: root.ScopeID, WorkspaceID: root.WorkspaceID, RepoPrefix: root.RepoPrefix, ProjectID: root.ProjectID, AnalysisContractSnapshot: analysiscontract.ContractSnapshot()}))
		require.NoError(t, first.Close())
		reopened, err := graph_sqlite.Open(path)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, reopened.Close()) })
		store = reopened
	} else {
		require.NoError(t, store.AddBatchContext(t.Context(), nodes, edges))
	}
	service, err := queryserv.NewService(store)
	require.NoError(t, err)
	return service
}
