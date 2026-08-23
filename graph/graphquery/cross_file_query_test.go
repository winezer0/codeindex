package graphquery

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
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

			result := mustQueryContext(t, mustQueryEngine(t, store), context.Background(), QueryRequest{
				Starts: []string{"handler"}, Targets: []string{"command"}, Direction: DirectionBidirectional,
				Policy: Policy{
					AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls},
					MaxDepth:     4,
					ReturnMode:   ReturnShortestPair,
				},
			})

			require.False(t, result.Truncated)
			require.Len(t, result.Paths, 1)
			require.Equal(t, []string{"handler", "execute", "command"}, result.Paths[0].Nodes)
			require.Equal(t, []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeCalls}, edgeKinds(result.Paths[0]))
			require.Equal(t, []string{"internal/handlers/handler.go", "internal/services/exec.go"}, edgeFiles(result.Paths[0]))
		})
	}
}

// TestQueryBetweenSeedsFindsCrossFileCallChain verifies qualified-name seed resolution.
func TestQueryBetweenSeedsFindsCrossFileCallChain(t *testing.T) {
	store := newSQLiteTestStore(t)
	addCrossFileCallChain(store)

	result, err := mustQueryEngine(t, store).QueryBetweenSeeds(
		context.Background(),
		[]SeedQuery{{QualName: "handlers.Handle", FilePath: "internal/handlers/handler.go"}},
		[]SeedQuery{{QualName: "os/exec.Command", FilePath: "stdlib/os/exec.go"}},
		Policy{AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, MaxDepth: 4},
	)

	require.NoError(t, err)
	require.Len(t, result.Sources, 1)
	require.Len(t, result.Targets, 1)
	require.Len(t, result.Paths, 1)
	require.Equal(t, []string{"handler", "execute", "command"}, result.Paths[0].Nodes)
	require.Equal(t, "handlers.Handle", result.Sources[0].Node.QualName)
	require.Equal(t, "os/exec.Command", result.Targets[0].Node.QualName)
}

// TestChainQueryServiceHydratesCrossFileChain verifies the consumer-facing chain result.
func TestChainQueryServiceHydratesCrossFileChain(t *testing.T) {
	store := newSQLiteTestStore(t)
	addCrossFileCallChain(store)

	chains, err := mustChainQueryService(t, store, nil).QueryChains(
		context.Background(),
		QueryRequest{
			Starts:    []string{"handler"},
			Targets:   []string{"command"},
			Direction: DirectionBidirectional,
			Policy:    Policy{AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, MaxDepth: 4},
		},
		HydrateOptions{IncludeDefinitions: false, IncludeCallSites: false},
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

	result := mustQueryContext(t, mustQueryEngine(t, store), context.Background(), QueryRequest{
		Starts: []string{"dispatch-handler"}, Targets: []string{"command"}, Direction: DirectionBidirectional,
		Policy: Policy{
			AllowedKinds:    []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeDispatchesTo},
			IncludeDispatch: true,
			MaxDepth:        5,
		},
	})

	require.Len(t, result.Paths, 1)
	require.Equal(t, []string{"dispatch-handler", "runner-run", "shell-run", "command"}, result.Paths[0].Nodes)
	require.Equal(t, basetypes.EdgeDispatchesTo, result.Paths[0].Edges[1].Kind)
	require.Empty(t, result.Paths[0].Edges[1].Vias)
	require.Equal(t, "internal/handlers/handler.go", result.Paths[0].Edges[0].SourceFile)
	require.Equal(t, "internal/services/shell_runner.go", result.Paths[0].Edges[2].SourceFile)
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
		ExtractorVersions: analysiscontract.ContractSnapshot(),
	}))
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	return store
}

// addCrossFileCallChain adds a minimal resolved chain with file-accurate metadata.
func addCrossFileCallChain(store graph_store.Store) {
	store.AddNodeContext(context.Background(), crossFileNode("handler", basetypes.KindFunction, "handlers.Handle", "internal/handlers/handler.go"))
	store.AddNodeContext(context.Background(), crossFileNode("execute", basetypes.KindFunction, "services.Execute", "internal/services/exec.go"))
	store.AddNodeContext(context.Background(), crossFileNode("command", basetypes.KindFunction, "os/exec.Command", "stdlib/os/exec.go"))
	store.AddEdgeContext(context.Background(), crossFileEdge("handler", "execute", "internal/handlers/handler.go", 14))
	store.AddEdgeContext(context.Background(), crossFileEdge("execute", "command", "internal/services/exec.go", 8))
}

// addCrossFileDispatchChain adds an interface call in one file and its implementation in another.
func addCrossFileDispatchChain(store graph_store.Store) {
	store.AddNodeContext(context.Background(), crossFileNode("dispatch-handler", basetypes.KindFunction, "handlers.Run", "internal/handlers/handler.go"))
	store.AddNodeContext(context.Background(), crossFileNode("runner", basetypes.KindInterface, "services.Runner", "internal/services/runner.go"))
	store.AddNodeContext(context.Background(), crossFileNode("shell-runner", basetypes.KindType, "services.ShellRunner", "internal/services/shell_runner.go"))
	store.AddNodeContext(context.Background(), crossFileMethod("runner-run", "Runner", "internal/services/runner.go"))
	store.AddNodeContext(context.Background(), crossFileMethod("shell-run", "ShellRunner", "internal/services/shell_runner.go"))
	store.AddNodeContext(context.Background(), crossFileNode("command", basetypes.KindFunction, "os/exec.Command", "stdlib/os/exec.go"))

	store.AddEdgeContext(context.Background(), crossFileEdge("dispatch-handler", "runner-run", "internal/handlers/handler.go", 8))
	store.AddEdgeContext(context.Background(), crossFileEdge("shell-run", "command", "internal/services/shell_runner.go", 12))
	store.AddEdgeContext(context.Background(), &basetypes.Edge{From: "shell-runner", To: "runner", Kind: basetypes.EdgeImplements})
	store.AddEdgeContext(context.Background(), &basetypes.Edge{From: "runner-run", To: "runner", Kind: basetypes.EdgeMemberOf})
	store.AddEdgeContext(context.Background(), &basetypes.Edge{From: "shell-run", To: "shell-runner", Kind: basetypes.EdgeMemberOf})
}

// crossFileNode creates a node whose path proves that the chain crosses files.
func crossFileNode(id string, kind basetypes.NodeKind, qualName, filePath string) *basetypes.Node {
	scopeID, _ := scope.BuildScopeID("workspace-query", "repo-query", ".")
	return &basetypes.Node{
		ID: id, Kind: kind, Name: qualName[strings.LastIndex(qualName, ".")+1:], QualName: qualName,
		FilePath: filePath, StartLine: 1, EndLine: 20, Language: basetypes.LanguageGo,
		WorkspaceID: "workspace-query", RepoPrefix: "repo-query", ProjectID: ".", ScopeID: scopeID,
	}
}

// crossFileMethod creates a method node owned by a type in a separate file.
func crossFileMethod(id, typeName, filePath string) *basetypes.Node {
	scopeID, _ := scope.BuildScopeID("workspace-query", "repo-query", ".")
	return &basetypes.Node{
		ID: id, Kind: basetypes.KindMethod, Name: "Run", TypeName: typeName,
		QualName: "services." + typeName + ".Run", FilePath: filePath, StartLine: 5, EndLine: 15,
		Language: basetypes.LanguageGo, WorkspaceID: "workspace-query", RepoPrefix: "repo-query", ProjectID: ".", ScopeID: scopeID,
	}
}

// crossFileEdge creates a call edge with its originating source file and line.
func crossFileEdge(from, to, filePath string, line int) *basetypes.Edge {
	return &basetypes.Edge{From: from, To: to, Kind: basetypes.EdgeCalls, SourceFile: filePath, Line: line}
}

// edgeKinds returns the ordered edge kinds in one query path.
func edgeKinds(path Path) []basetypes.EdgeKind {
	result := make([]basetypes.EdgeKind, 0, len(path.Edges))
	for _, edge := range path.Edges {
		result = append(result, edge.Kind)
	}
	return result
}

// edgeFiles returns the ordered source files in one query path.
func edgeFiles(path Path) []string {
	result := make([]string, 0, len(path.Edges))
	for _, edge := range path.Edges {
		result = append(result, edge.SourceFile)
	}
	return result
}
