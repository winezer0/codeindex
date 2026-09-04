package graphquery

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestSeedQueryEntryPointsReturnPathsForAllDirections(t *testing.T) {
	graph := newSeedPathGraph()
	engine := newContextQueryEngine(graph)
	policy := Policy{AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}}
	forward, err := engine.QueryForwardSeeds(context.Background(), []SeedQuery{{NodeID: "sourceA"}}, policy)
	require.NoError(t, err)
	require.Len(t, forward.Sources, 1)
	require.Contains(t, forward.Nodes, "sourceA")
	require.Contains(t, forward.Nodes, "sinkA")
	require.Equal(t, []string{"sourceA", "middleA", "sinkA"}, forward.Paths[0].Nodes)
	reverse, err := engine.QueryReverseSeeds(context.Background(), []SeedQuery{{NodeID: "sinkA"}}, policy)
	require.NoError(t, err)
	require.Len(t, reverse.Targets, 1)
	require.Equal(t, []string{"sourceA", "middleA", "sinkA"}, reverse.Paths[0].Nodes)
	between, err := engine.QueryBetweenSeeds(context.Background(),
		[]SeedQuery{{NodeID: "sourceA"}, {NodeID: "sourceB"}},
		[]SeedQuery{{NodeID: "sinkA"}, {NodeID: "sinkB"}}, policy)
	require.NoError(t, err)
	require.Len(t, between.Sources, 2)
	require.Len(t, between.Targets, 2)
	require.Len(t, between.Paths, 2)
	require.Equal(t, []string{"sourceA", "middleA", "sinkA"}, between.Paths[0].Nodes)
	require.Equal(t, []string{"sourceB", "middleB", "sinkB"}, between.Paths[1].Nodes)
}
func TestSeedQueryReturnModesControlSamePairPaths(t *testing.T) {
	graph := graph_memory.New()
	for _, id := range []string{"source", "short", "longA", "longB", "sink"} {
		graph.AddNodeContext(context.Background(), &basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: id})
	}
	addSeedPathEdge(graph, "source", "short")
	addSeedPathEdge(graph, "short", "sink")
	addSeedPathEdge(graph, "source", "longA")
	addSeedPathEdge(graph, "longA", "longB")
	addSeedPathEdge(graph, "longB", "sink")
	engine := newContextQueryEngine(graph)
	tests := []struct {
		name      string
		mode      ReturnMode
		pathCount int
		want      []string
	}{
		{name: "best pairs", mode: ReturnBestPairs, pathCount: 1, want: []string{"source", "short", "sink"}},
		{name: "shortest pair", mode: ReturnShortestPair, pathCount: 1, want: []string{"source", "short", "sink"}},
		{name: "top paths", mode: ReturnTopPaths, pathCount: 2, want: []string{"source", "short", "sink"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := engine.QueryBetweenSeeds(context.Background(),
				[]SeedQuery{{NodeID: "source"}}, []SeedQuery{{NodeID: "sink"}}, Policy{Budget: Budget{MaxPaths: 10}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, ReturnMode: test.mode})
			require.NoError(t, err)
			require.Len(t, result.Paths, test.pathCount)
			require.Equal(t, test.want, result.Paths[0].Nodes)
		})
	}
}
func TestSeedQueryKeepsSharedEndpointPerSourceAndSink(t *testing.T) {
	graph := graph_memory.New()
	for _, id := range []string{"sourceA", "sourceB", "shared", "sink"} {
		graph.AddNodeContext(context.Background(), &basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: id})
	}
	addSeedPathEdge(graph, "sourceA", "shared")
	addSeedPathEdge(graph, "sourceB", "shared")
	addSeedPathEdge(graph, "shared", "sink")
	engine := newContextQueryEngine(graph)
	policy := Policy{AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}}
	forward, err := engine.QueryForwardSeeds(context.Background(), []SeedQuery{
		{NodeID: "sourceA"}, {NodeID: "sourceB"},
	}, policy)
	require.NoError(t, err)
	require.Len(t, forward.Paths, 2)
	require.Equal(t, []string{"sourceA", "shared", "sink"}, forward.Paths[0].Nodes)
	require.Equal(t, []string{"sourceB", "shared", "sink"}, forward.Paths[1].Nodes)
	reverse, err := engine.QueryReverseSeeds(context.Background(), []SeedQuery{{NodeID: "sink"}}, policy)
	require.NoError(t, err)
	require.Len(t, reverse.Paths, 2)
	require.Equal(t, []string{"sourceA", "shared", "sink"}, reverse.Paths[0].Nodes)
	require.Equal(t, []string{"sourceB", "shared", "sink"}, reverse.Paths[1].Nodes)
}
func TestSeedQueryHonorsCancelledContext(t *testing.T) {
	graph := newSeedPathGraph()
	engine := newContextQueryEngine(graph)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := engine.QueryForwardSeeds(ctx, []SeedQuery{{NodeID: "sourceA"}}, Policy{})
	require.ErrorIs(t, err, context.Canceled)
}
func TestSeedQueryHonorsTraversalDepthBudget(t *testing.T) {
	graph := newSeedPathGraph()
	engine := newContextQueryEngine(graph)
	result, err := engine.QueryBetweenSeeds(context.Background(), []SeedQuery{{NodeID: "sourceA"}}, []SeedQuery{{NodeID: "sinkA"}}, Policy{Budget: Budget{MaxDepth: 1}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}})
	require.NoError(t, err)
	require.Empty(t, result.Paths)
	require.True(t, result.Truncated)
}
func TestSeedQueryBuildsSQLCallChainFromImportBoundSeed(t *testing.T) {
	graph := newSeedContextGraph()
	method := seedMethod("sql-query", "database/sql.DB.QueryContext", "database/sql", "DB", basetypes.ModuleStandardLibrary)
	sink := canonicalSeedNode(&basetypes.Node{ID: "sql-sink", Kind: basetypes.KindFunction, Name: "Exec", WorkspaceID: seedScope().WorkspaceID, ScopeID: seedScope().ScopeID, ProjectID: "app", RepoPrefix: "repo", Language: basetypes.LanguageGo})
	graph.AddNodeContext(context.Background(), method)
	graph.AddNodeContext(context.Background(), sink)
	graph.AddEdgeContext(context.Background(), seedCallEdge(seedHandlerID(), method.ID, "handler.go", ""))
	graph.AddEdgeContext(context.Background(), seedCallEdge(method.ID, sink.ID, "db.go", basetypes.OriginASTResolved))
	require.NoError(t, graph.ReplaceImportBindingsInScopeContext(context.Background(), seedScope(), "handler.go", []graph_store.ImportBinding{{BindingKind: basetypes.ImportBindingKindNamed,
		RepoPrefix: "repo", ProjectID: "app", FilePath: "handler.go", ImportPath: "database/sql", LocalName: "db", ImportedName: "db",
	}}))
	result, err := newContextQueryEngine(graph).QueryBetweenSeeds(context.Background(),
		[]SeedQuery{{Text: "db.QueryContext", ContextNodeID: seedHandlerID(), FilePath: "handler.go"}},
		[]SeedQuery{{NodeID: sink.ID}},
		Policy{AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, AllowFuzzySeeds: true},
	)
	require.NoError(t, err)
	require.Len(t, result.Sources, 1)
	require.Equal(t, method.ID, result.Sources[0].Node.ID)
	require.Len(t, result.Paths, 1)
	require.Equal(t, []string{method.ID, sink.ID}, result.Paths[0].Nodes)
}
func newSeedPathGraph() *graph_memory.Graph {
	graph := graph_memory.New()
	for _, id := range []string{"sourceA", "sourceB", "middleA", "middleB", "sinkA", "sinkB"} {
		graph.AddNodeContext(context.Background(), &basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: id})
	}
	addSeedPathEdge(graph, "sourceA", "middleA")
	addSeedPathEdge(graph, "middleA", "sinkA")
	addSeedPathEdge(graph, "sourceB", "middleB")
	addSeedPathEdge(graph, "middleB", "sinkB")
	return graph
}
func addSeedPathEdge(graph *graph_memory.Graph, from, to string) {
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: from, To: to, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved})
}
