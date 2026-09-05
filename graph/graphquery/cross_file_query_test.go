package graphquery_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/chain"
	"github.com/winezer0/codeindex/graph/graphquery/compose"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestQueryBetweenFindsCrossFileCallChain verifies a persisted call chain across files.
func TestQueryBetweenFindsCrossFileCallChain(t *testing.T) {
	tests := []struct {
		name  string
		store func(t *testing.T) graph_store.Store
	}{
		{name: "memory", store: func(t *testing.T) graph_store.Store { return graph_memory.New() }},
		{name: "sqlite", store: newSQLiteTestStore},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := test.store(t)
			addCrossFileCallChain(store)
			result := mustRootQueryContext(t, mustComposedEngine(t, store), context.Background(), graphquery.QueryRequest{
				Starts:  []string{crossFileNodeID("handler", basetypes.KindFunction, "handlers.Handle", "internal/handlers/handler.go")},
				Targets: []string{crossFileNodeID("command", basetypes.KindFunction, "os/exec.Command", "stdlib/os/exec.go")}, Direction: querypolicy.DirectionBidirectional,
				Policy: querypolicy.Policy{Budget: querypolicy.Budget{MaxDepth: 4}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls},

					ReturnMode: querypolicy.ReturnShortestPair,
				},
			})
			require.False(t, result.Truncated)
			require.Len(t, result.Paths, 1)
			require.Equal(t, []string{
				crossFileNodeID("handler", basetypes.KindFunction, "handlers.Handle", "internal/handlers/handler.go"),
				crossFileNodeID("execute", basetypes.KindFunction, "services.Execute", "internal/services/exec.go"),
				crossFileNodeID("command", basetypes.KindFunction, "os/exec.Command", "stdlib/os/exec.go"),
			}, result.Paths[0].Nodes)
			require.Equal(t, []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeCalls}, edgeKinds(result.Paths[0]))
			require.Equal(t, []string{"internal/handlers/handler.go", "internal/services/exec.go"}, edgeFiles(result.Paths[0]))
		})
	}
}

// TestQueryBetweenSeedsFindsCrossFileCallChain verifies qualified-name seed resolution.
func TestQueryBetweenSeedsFindsCrossFileCallChain(t *testing.T) {
	store := newSQLiteTestStore(t)
	addCrossFileCallChain(store)
	result, err := mustComposedEngine(t, store).Seed.QueryBetween(
		context.Background(),
		[]graphquery.SeedQuery{{QualName: "handlers.Handle", FilePath: "internal/handlers/handler.go"}},
		[]graphquery.SeedQuery{{QualName: "os/exec.Command", FilePath: "stdlib/os/exec.go"}},
		querypolicy.Policy{Budget: querypolicy.Budget{MaxDepth: 4}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}},
	)
	require.NoError(t, err)
	require.Len(t, result.Sources, 1)
	require.Len(t, result.Targets, 1)
	require.Len(t, result.Paths, 1)
	require.Equal(t, []string{
		crossFileNodeID("handler", basetypes.KindFunction, "handlers.Handle", "internal/handlers/handler.go"),
		crossFileNodeID("execute", basetypes.KindFunction, "services.Execute", "internal/services/exec.go"),
		crossFileNodeID("command", basetypes.KindFunction, "os/exec.Command", "stdlib/os/exec.go"),
	}, result.Paths[0].Nodes)
	require.Equal(t, "handlers.Handle", result.Sources[0].Node.QualName)
	require.Equal(t, "os/exec.Command", result.Targets[0].Node.QualName)
}

// TestChainQueryServiceHydratesCrossFileChain verifies the consumer-facing chain result.
func TestChainQueryServiceHydratesCrossFileChain(t *testing.T) {
	store := newSQLiteTestStore(t)
	addCrossFileCallChain(store)
	chains, err := mustRootChainService(t, store).QueryChains(
		context.Background(),
		graphquery.QueryRequest{
			Starts:    []string{crossFileNodeID("handler", basetypes.KindFunction, "handlers.Handle", "internal/handlers/handler.go")},
			Targets:   []string{crossFileNodeID("command", basetypes.KindFunction, "os/exec.Command", "stdlib/os/exec.go")},
			Direction: querypolicy.DirectionBidirectional,
			Policy:    querypolicy.Policy{Budget: querypolicy.Budget{MaxDepth: 4}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}},
		},
		graphquery.HydrateOptions{IncludeDefinitions: false, IncludeCallSites: false},
	)
	require.NoError(t, err)
	require.Len(t, chains, 1)
	require.Equal(t, "internal/handlers/handler.go", chains[0].Source.Node.FilePath)
	require.Equal(t, "stdlib/os/exec.go", chains[0].Sink.Node.FilePath)
	require.Len(t, chains[0].Hops, 2)
	require.Equal(t, "internal/services/exec.go", chains[0].Hops[0].To.FilePath)
}

// TestQueryBetweenProjectsCrossFileInterfaceDispatch verifies query-time polymorphic dispatch.
func TestQueryBetweenProjectsCrossFileInterfaceDispatch(t *testing.T) {
	store := newSQLiteTestStore(t)
	addCrossFileDispatchChain(store)
	result := mustRootQueryContext(t, mustComposedEngine(t, store), context.Background(), graphquery.QueryRequest{
		Starts:  []string{crossFileNodeID("dispatch-handler", basetypes.KindFunction, "handlers.Run", "internal/handlers/handler.go")},
		Targets: []string{crossFileNodeID("command", basetypes.KindFunction, "os/exec.Command", "stdlib/os/exec.go")}, Direction: querypolicy.DirectionBidirectional,
		Policy: querypolicy.Policy{Budget: querypolicy.Budget{MaxDepth: 5}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeMethodDispatchTo},
			IncludeMethodDispatch: true,
		},
	})
	require.Len(t, result.Paths, 1)
	require.Equal(t, []string{
		crossFileNodeID("dispatch-handler", basetypes.KindFunction, "handlers.Run", "internal/handlers/handler.go"),
		crossFileMethodID("runner-run", "Runner", "internal/services/runner.go"),
		crossFileMethodID("shell-run", "ShellRunner", "internal/services/shell_runner.go"),
		crossFileNodeID("command", basetypes.KindFunction, "os/exec.Command", "stdlib/os/exec.go"),
	}, result.Paths[0].Nodes)
	require.Equal(t, basetypes.EdgeMethodDispatchTo, result.Paths[0].Edges[1].Kind)
	require.Empty(t, result.Paths[0].Edges[1].Vias)
	require.Equal(t, "internal/handlers/handler.go", result.Paths[0].Edges[0].SourceFile)
	require.Equal(t, "internal/services/shell_runner.go", result.Paths[0].Edges[2].SourceFile)
}

func mustComposedEngine(t testing.TB, reader graph_store.ContextQueryReader) *graphquery.QueryEngine {
	t.Helper()
	engine, err := compose.NewEngine(context.Background(), reader)
	require.NoError(t, err)
	return engine
}

func mustRootQueryContext(t testing.TB, engine *graphquery.QueryEngine, ctx context.Context, request graphquery.QueryRequest) graphquery.QueryResult {
	t.Helper()
	result, err := engine.Traverse.QueryContext(ctx, request)
	require.NoError(t, err)
	return result
}

func mustRootChainService(t testing.TB, reader graph_store.ContextQueryReader) *chain.Service {
	t.Helper()
	engine := mustComposedEngine(t, reader)
	service, err := chain.NewService(context.Background(), reader, engine.Traverse, nil)
	require.NoError(t, err)
	return service
}

// newSQLiteTestStore creates a real SQLite-backed graph reader for integration tests.
func newSQLiteTestStore(t *testing.T) graph_store.Store {
	t.Helper()
	store, err := graph_sqlite.Open(":memory:")
	require.NoError(t, err)
	scopeID, err := scope.BuildScopeID("workspace-query", "repo-query", ".")
	require.NoError(t, err)
	require.NoError(t, store.SetRepoIndexStateContext(context.Background(), graph_store.RepoIndexState{
		ScopeID: scopeID, WorkspaceID: "workspace-query", RepoPrefix: "repo-query", ProjectID: ".",
		AnalysisContractSnapshot: analysiscontract.ContractSnapshot(),
	}))
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	return store
}

// addCrossFileCallChain adds a minimal resolved chain with file-accurate metadata.
func addCrossFileCallChain(store graph_store.Store) {
	handler := crossFileNode("handler", basetypes.KindFunction, "handlers.Handle", "internal/handlers/handler.go")
	execute := crossFileNode("execute", basetypes.KindFunction, "services.Execute", "internal/services/exec.go")
	command := crossFileNode("command", basetypes.KindFunction, "os/exec.Command", "stdlib/os/exec.go")
	store.AddNodeContext(context.Background(), handler)
	store.AddNodeContext(context.Background(), execute)
	store.AddNodeContext(context.Background(), command)
	store.AddEdgeContext(context.Background(), crossFileEdge(handler.ID, execute.ID, "internal/handlers/handler.go", 14))
	store.AddEdgeContext(context.Background(), crossFileEdge(execute.ID, command.ID, "internal/services/exec.go", 8))
}

// addCrossFileDispatchChain adds an interface call in one file and its implementation in another.
func addCrossFileDispatchChain(store graph_store.Store) {
	dispatchHandler := crossFileNode("dispatch-handler", basetypes.KindFunction, "handlers.Run", "internal/handlers/handler.go")
	runner := crossFileNode("runner", basetypes.KindInterface, "services.Runner", "internal/services/runner.go")
	shellRunner := crossFileNode("shell-runner", basetypes.KindType, "services.ShellRunner", "internal/services/shell_runner.go")
	runnerRun := crossFileMethod("runner-run", "Runner", "internal/services/runner.go")
	shellRun := crossFileMethod("shell-run", "ShellRunner", "internal/services/shell_runner.go")
	command := crossFileNode("command", basetypes.KindFunction, "os/exec.Command", "stdlib/os/exec.go")
	for _, node := range []*basetypes.Node{dispatchHandler, runner, shellRunner, runnerRun, shellRun, command} {
		store.AddNodeContext(context.Background(), node)
	}
	store.AddEdgeContext(context.Background(), crossFileEdge(dispatchHandler.ID, runnerRun.ID, "internal/handlers/handler.go", 8))
	store.AddEdgeContext(context.Background(), crossFileEdge(shellRun.ID, command.ID, "internal/services/shell_runner.go", 12))
	store.AddEdgeContext(context.Background(), &basetypes.Edge{From: shellRunner.ID, To: runner.ID, Kind: basetypes.EdgeImplements})
	store.AddEdgeContext(context.Background(), &basetypes.Edge{From: runnerRun.ID, To: runner.ID, Kind: basetypes.EdgeMemberOf})
	store.AddEdgeContext(context.Background(), &basetypes.Edge{From: shellRun.ID, To: shellRunner.ID, Kind: basetypes.EdgeMemberOf})
}

// crossFileNode creates a node whose path proves that the chain crosses files.
func crossFileNode(id string, kind basetypes.NodeKind, qualName, filePath string) *basetypes.Node {
	scopeID, _ := scope.BuildScopeID("workspace-query", "repo-query", ".")
	node := &basetypes.Node{
		ID: id, Kind: kind, Name: qualName[strings.LastIndex(qualName, ".")+1:], QualName: qualName,
		FilePath: filePath, StartLine: 1, EndLine: 20, Language: basetypes.LanguageGo,
		WorkspaceID: "workspace-query", RepoPrefix: "repo-query", ProjectID: ".", ScopeID: scopeID,
	}
	node.InitNodeID()
	return node
}

// crossFileMethod creates a method node owned by a type in a separate file.
func crossFileMethod(id, typeName, filePath string) *basetypes.Node {
	scopeID, _ := scope.BuildScopeID("workspace-query", "repo-query", ".")
	node := &basetypes.Node{
		ID: id, Kind: basetypes.KindMethod, Name: "Run", TypeName: typeName,
		QualName: "services." + typeName + ".Run", FilePath: filePath, StartLine: 5, EndLine: 15,
		Language: basetypes.LanguageGo, WorkspaceID: "workspace-query", RepoPrefix: "repo-query", ProjectID: ".", ScopeID: scopeID,
	}
	node.InitNodeID()
	return node
}
func crossFileNodeID(id string, kind basetypes.NodeKind, qualName, filePath string) string {
	return crossFileNode(id, kind, qualName, filePath).ID
}
func crossFileMethodID(id, typeName, filePath string) string {
	return crossFileMethod(id, typeName, filePath).ID
}

// crossFileEdge creates a call edge with its originating source file and line.
func crossFileEdge(from, to, filePath string, line int) *basetypes.Edge {
	return &basetypes.Edge{From: from, To: to, Kind: basetypes.EdgeCalls, SourceFile: filePath, Line: line}
}

// edgeKinds returns the ordered edge kinds in one query path.
func edgeKinds(path graphquery.Path) []basetypes.EdgeKind {
	result := make([]basetypes.EdgeKind, 0, len(path.Edges))
	for _, edge := range path.Edges {
		result = append(result, edge.Kind)
	}
	return result
}

// edgeFiles returns the ordered source files in one query path.
func edgeFiles(path graphquery.Path) []string {
	result := make([]string, 0, len(path.Edges))
	for _, edge := range path.Edges {
		result = append(result, edge.SourceFile)
	}
	return result
}
