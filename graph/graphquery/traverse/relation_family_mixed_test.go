package traverse

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

func TestMixedRelationFamiliesPreservePathAcrossDirections(t *testing.T) {
	graph := graph_memory.New()
	for _, id := range []string{"source", "implementation", "handler", "value", "sink"} {
		graph.AddNodeContext(context.Background(), &basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: id})
	}
	edges := []*basetypes.Edge{
		mixedEdge("source", "implementation", basetypes.EdgeImplements, "types.go", 10),
		mixedEdge("implementation", "handler", basetypes.EdgeCalls, "handler.go", 20),
		mixedEdge("handler", "value", basetypes.EdgeWrites, "handler.go", 21),
		mixedEdge("value", "sink", basetypes.EdgeValueFlow, "handler.go", 22),
	}
	for _, edge := range edges {
		graph.AddEdgeContext(context.Background(), edge)
	}
	policy := Policy{Budget: Budget{MaxDepth: 8}, AllowedFamilies: []basetypes.RelationFamily{
		basetypes.RelationType,
		basetypes.RelationExecution,
		basetypes.RelationAccess,
		basetypes.RelationDataFlow,
	},
	}
	engine := newEngine(graph)
	wantNodes := []string{"source", "implementation", "handler", "value", "sink"}
	wantFamilies := []basetypes.RelationFamily{
		basetypes.RelationType,
		basetypes.RelationExecution,
		basetypes.RelationAccess,
		basetypes.RelationDataFlow,
	}
	t.Run("forward", func(t *testing.T) {
		result := mustQueryContext(t, engine, context.Background(), QueryRequest{
			Starts: []string{"source"}, Targets: []string{"sink"},
			Direction: querypolicy.DirectionForward, Policy: policy,
		})
		assertMixedPath(t, result, wantNodes, wantFamilies, edges)
	})
	t.Run("reverse", func(t *testing.T) {
		result := mustQueryContext(t, engine, context.Background(), QueryRequest{
			Starts: []string{"sink"}, Targets: []string{"source"},
			Direction: querypolicy.DirectionReverse, Policy: policy,
		})
		assertMixedPath(t, result, wantNodes, wantFamilies, edges)
	})
	t.Run("bidirectional", func(t *testing.T) {
		result := mustQueryContext(t, engine, context.Background(), QueryRequest{
			Starts: []string{"source"}, Targets: []string{"sink"}, Direction: querypolicy.DirectionBidirectional, Policy: policy,
		})
		assertMixedPath(t, result, wantNodes, wantFamilies, edges)
	})
}
func TestMixedRelationFamiliesKeepRouteProjectionProvenance(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "route", Kind: basetypes.KindContract, Name: "GET /unsafe", Meta: map[string]any{
		basetypes.MetaContractType: basetypes.ContractHTTP,
	}})
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "Handler"})
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "sink", Kind: basetypes.KindFunction, Name: "Sink"})
	provides := mixedEdge("handler", "route", basetypes.EdgeProvides, "routes.go", 8)
	calls := mixedEdge("handler", "sink", basetypes.EdgeCalls, "handler.go", 18)
	graph.AddEdgeContext(context.Background(), provides)
	graph.AddEdgeContext(context.Background(), calls)
	result := mustQueryContext(t, mustEngine(t, graph), context.Background(), QueryRequest{
		Starts: []string{"route"}, Direction: querypolicy.DirectionForward,
		Policy: Policy{Budget: Budget{MaxDepth: 4}, AllowedFamilies: []basetypes.RelationFamily{basetypes.RelationContract, basetypes.RelationExecution},
			IncludeRouteHandlers: true,
		},
	})
	require.Len(t, result.Paths, 1)
	path := result.Paths[0]
	require.Equal(t, []string{"route", "handler", "sink"}, path.Nodes)
	require.Equal(t, []basetypes.EdgeKind{basetypes.EdgeRouteToHandler, basetypes.EdgeCalls}, edgeKinds(path))
	require.Equal(t, basetypes.EdgeProvides, path.RelationContexts[0].ProjectionSource)
	require.Empty(t, path.RelationContexts[0].Vias)
	require.Equal(t, basetypes.RelationExecution, path.RelationContexts[0].Relation.Family)
	require.Equal(t, basetypes.RelationExecution, path.RelationContexts[1].Relation.Family)
}
func TestMixedRelationFamiliesKeepDispatchProjection(t *testing.T) {
	graph := newQueryGraph()
	addQueryNode(graph, &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "Source"})
	addQueryNode(graph, &basetypes.Node{ID: "iface", Kind: basetypes.KindInterface, Name: "Runner"})
	addQueryNode(graph, &basetypes.Node{ID: "impl", Kind: basetypes.KindType, Name: "ShellRunner"})
	addQueryNode(graph, &basetypes.Node{ID: "ifaceRun", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Runner"})
	addQueryNode(graph, &basetypes.Node{ID: "implRun", Kind: basetypes.KindMethod, Name: "Run", TypeName: "ShellRunner"})
	addQueryNode(graph, &basetypes.Node{ID: "sink", Kind: basetypes.KindFunction, Name: "Sink"})
	addQueryEdge(graph, "source", "ifaceRun", basetypes.EdgeCalls)
	addQueryEdge(graph, "implRun", "sink", basetypes.EdgeCalls)
	addQueryEdge(graph, "impl", "iface", basetypes.EdgeImplements)
	addQueryEdge(graph, "ifaceRun", "iface", basetypes.EdgeMemberOf)
	addQueryEdge(graph, "implRun", "impl", basetypes.EdgeMemberOf)
	result := mustQueryContext(t, newEngine(graph, mustMethodDispatchProjector(t, graph)), context.Background(), QueryRequest{
		Starts: []string{"source"}, Direction: querypolicy.DirectionForward,
		Policy: Policy{Budget: Budget{MaxDepth: 4}, AllowedFamilies: []basetypes.RelationFamily{basetypes.RelationExecution},
			IncludeMethodDispatch: true,
		},
	})
	require.Len(t, result.Paths, 1)
	path := result.Paths[0]
	require.Equal(t, []string{"source", "ifaceRun", "implRun", "sink"}, path.Nodes)
	require.Equal(t, []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeMethodDispatchTo, basetypes.EdgeCalls}, edgeKinds(path))
	require.Equal(t, basetypes.EdgeImplements, path.RelationContexts[1].ProjectionSource)
}
func TestMixedAccessAndDataFlowFamilies(t *testing.T) {
	graph := newQueryGraph()
	for _, id := range []string{"source", "field", "argument", "sink"} {
		addQueryNode(graph, &basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: id})
	}
	addQueryEdge(graph, "source", "field", basetypes.EdgeWrites)
	addQueryEdge(graph, "field", "argument", basetypes.EdgeValueFlow)
	addQueryEdge(graph, "argument", "sink", basetypes.EdgeArgOf)
	result := mustQueryContext(t, newEngine(graph), context.Background(), QueryRequest{
		Starts: []string{"source"}, Targets: []string{"sink"}, Direction: querypolicy.DirectionBidirectional,
		Policy: Policy{Budget: Budget{MaxPaths: 4}, AllowedFamilies: []basetypes.RelationFamily{basetypes.RelationAccess, basetypes.RelationDataFlow},
			ReturnMode: querypolicy.ReturnTopPaths,
		},
	})
	require.Len(t, result.Paths, 1)
	require.Equal(t, []string{"source", "field", "argument", "sink"}, result.Paths[0].Nodes)
	require.Equal(t, []basetypes.RelationFamily{basetypes.RelationAccess, basetypes.RelationDataFlow, basetypes.RelationDataFlow}, relationFamilies(result.Paths[0]))
}
func mixedEdge(from, to string, kind basetypes.EdgeKind, file string, line int) *basetypes.Edge {
	return &basetypes.Edge{
		From: from, To: to, Kind: kind, SourceFile: file, Line: line,
		Origin: basetypes.OriginASTResolved,
	}
}
func assertMixedPath(t *testing.T, result QueryResult, nodes []string, families []basetypes.RelationFamily, edges []*basetypes.Edge) {
	t.Helper()
	require.Len(t, result.Paths, 1)
	path := result.Paths[0]
	require.Equal(t, nodes, path.Nodes)
	require.Equal(t, families, relationFamilies(path))
	require.Len(t, path.Edges, len(edges))
	for index, edge := range edges {
		require.Same(t, edge, path.Edges[index])
	}
}
func relationFamilies(path Path) []basetypes.RelationFamily {
	result := make([]basetypes.RelationFamily, 0, len(path.RelationContexts))
	for _, context := range path.RelationContexts {
		result = append(result, context.Relation.Family)
	}
	return result
}
