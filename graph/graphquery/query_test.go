package graphquery

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

func TestQueryForwardTraversesRouteProjection(t *testing.T) {
	graph := newQueryGraph()
	addQueryNode(graph, &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "Source"})
	addQueryNode(graph, &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "Handler"})
	addQueryNode(graph, &basetypes.Node{ID: "sink", Kind: basetypes.KindFunction, Name: "Sink"})
	addQueryNode(graph, &basetypes.Node{ID: "route", Kind: basetypes.KindContract, Name: "GET /unsafe", Meta: map[string]any{basetypes.MetaContractType: basetypes.ContractHTTP}})
	addQueryEdge(graph, "source", "handler", basetypes.EdgeCalls)
	addQueryEdge(graph, "handler", "route", basetypes.EdgeProvides)
	addQueryEdge(graph, "handler", "sink", basetypes.EdgeCalls)

	engine := mustQueryEngine(t, graph)
	result := mustQueryContext(t, engine, context.Background(), QueryRequest{
		Starts: []string{"route"}, Direction: DirectionForward,
		Policy: Policy{
			AllowedKinds:  []basetypes.EdgeKind{basetypes.EdgeRouteDispatches, basetypes.EdgeCalls},
			IncludeRoutes: true,
		},
	})

	require.Len(t, result.Paths, 1)
	require.Equal(t, []string{"route", "handler", "sink"}, result.Paths[0].Nodes)
	require.Equal(t, basetypes.EdgeRouteDispatches, result.Paths[0].Edges[0].Kind)
}

func TestQueryReverseUsesSinkAsInput(t *testing.T) {
	graph := newQueryGraph()
	addQueryNode(graph, &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "Handler"})
	addQueryNode(graph, &basetypes.Node{ID: "sink", Kind: basetypes.KindFunction, Name: "Sink"})
	addQueryNode(graph, &basetypes.Node{ID: "route", Kind: basetypes.KindContract, Name: "GET /unsafe", Meta: map[string]any{basetypes.MetaContractType: basetypes.ContractHTTP}})
	addQueryEdge(graph, "handler", "route", basetypes.EdgeProvides)
	addQueryEdge(graph, "handler", "sink", basetypes.EdgeCalls)

	engine := mustQueryEngine(t, graph)
	result := mustQueryContext(t, engine, context.Background(), QueryRequest{
		Starts: []string{"sink"}, Direction: DirectionReverse,
		Policy: Policy{
			AllowedKinds:  []basetypes.EdgeKind{basetypes.EdgeRouteDispatches, basetypes.EdgeCalls},
			IncludeRoutes: true,
		},
	})

	require.NotEmpty(t, result.Paths)
	require.Equal(t, []string{"route", "handler", "sink"}, result.Paths[0].Nodes)
}

func TestQueryBidirectionalFindsCallPath(t *testing.T) {
	graph := newQueryGraph()
	for _, id := range []string{"source", "middle", "sink"} {
		addQueryNode(graph, &basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: id})
	}
	addQueryEdge(graph, "source", "middle", basetypes.EdgeCalls)
	addQueryEdge(graph, "middle", "sink", basetypes.EdgeCalls)

	engine := NewContextQueryEngine(graph)
	result := mustQueryContext(t, engine, context.Background(), QueryRequest{
		Starts: []string{"source"}, Targets: []string{"sink"}, Direction: DirectionBidirectional,
		Policy: Policy{AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}},
	})

	require.Len(t, result.Paths, 1)
	require.Equal(t, []string{"source", "middle", "sink"}, result.Paths[0].Nodes)
}

func TestQueryBidirectionalKeepsShortestPathForSameEndpoints(t *testing.T) {
	graph := newQueryGraph()
	for _, id := range []string{"source", "short", "longA", "longB", "sink"} {
		addQueryNode(graph, &basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: id})
	}
	addQueryEdge(graph, "source", "short", basetypes.EdgeCalls)
	addQueryEdge(graph, "short", "sink", basetypes.EdgeCalls)
	addQueryEdge(graph, "source", "longA", basetypes.EdgeCalls)
	addQueryEdge(graph, "longA", "longB", basetypes.EdgeCalls)
	addQueryEdge(graph, "longB", "sink", basetypes.EdgeCalls)

	engine := NewContextQueryEngine(graph)
	result := mustQueryContext(t, engine, context.Background(), QueryRequest{
		Starts: []string{"source"}, Targets: []string{"sink"}, Direction: DirectionBidirectional,
		Policy: Policy{AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}},
	})

	require.Len(t, result.Paths, 1)
	require.Equal(t, []string{"source", "short", "sink"}, result.Paths[0].Nodes)
}

func TestQueryBidirectionalKeepsOnePathPerEndpointPair(t *testing.T) {
	graph := newQueryGraph()
	for _, id := range []string{"sourceA", "sourceB", "sinkA", "sinkB"} {
		addQueryNode(graph, &basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: id})
	}
	addQueryEdge(graph, "sourceA", "sinkA", basetypes.EdgeCalls)
	addQueryEdge(graph, "sourceB", "sinkB", basetypes.EdgeCalls)

	engine := NewContextQueryEngine(graph)
	result := mustQueryContext(t, engine, context.Background(), QueryRequest{
		Starts: []string{"sourceA", "sourceB"}, Targets: []string{"sinkA", "sinkB"}, Direction: DirectionBidirectional,
		Policy: Policy{AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}},
	})

	require.Len(t, result.Paths, 2)
	require.Equal(t, []string{"sourceA", "sinkA"}, result.Paths[0].Nodes)
	require.Equal(t, []string{"sourceB", "sinkB"}, result.Paths[1].Nodes)
}

func TestQueryBetweenTopPathsReturnsMultipleRoutes(t *testing.T) {
	graph := newQueryGraph()
	for _, id := range []string{"source", "branchA", "branchB", "sink"} {
		addQueryNode(graph, &basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: id})
	}
	addQueryEdge(graph, "source", "branchA", basetypes.EdgeCalls)
	addQueryEdge(graph, "branchA", "sink", basetypes.EdgeCalls)
	addQueryEdge(graph, "source", "branchB", basetypes.EdgeCalls)
	addQueryEdge(graph, "branchB", "sink", basetypes.EdgeCalls)

	engine := NewContextQueryEngine(graph)
	result := mustQueryContext(t, engine, context.Background(), QueryRequest{
		Starts: []string{"source"}, Targets: []string{"sink"}, Direction: DirectionBidirectional,
		Policy: Policy{
			AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls},
			ReturnMode:   ReturnTopPaths,
			MaxPaths:     10,
		},
	})

	require.Len(t, result.Paths, 2)
	require.Equal(t, []string{"source", "branchA", "sink"}, result.Paths[0].Nodes)
	require.Equal(t, []string{"source", "branchB", "sink"}, result.Paths[1].Nodes)
}

func TestQueryBetweenSupportsNamedReturnModes(t *testing.T) {
	graph := newQueryGraph()
	for _, id := range []string{"source", "branch", "sink"} {
		addQueryNode(graph, &basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: id})
	}
	addQueryEdge(graph, "source", "branch", basetypes.EdgeCalls)
	addQueryEdge(graph, "branch", "sink", basetypes.EdgeCalls)

	engine := NewContextQueryEngine(graph)
	for _, mode := range []ReturnMode{ReturnBestPairs, ReturnShortestPair, ReturnTopPaths} {
		result := mustQueryContext(t, engine, context.Background(), QueryRequest{
			Starts: []string{"source"}, Targets: []string{"sink"}, Direction: DirectionBidirectional,
			Policy: Policy{
				AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls},
				ReturnMode:   mode,
				MaxPaths:     10,
			},
		})
		require.Len(t, result.Paths, 1, "mode %s", mode)
		require.Equal(t, []string{"source", "branch", "sink"}, result.Paths[0].Nodes)
	}
}

func TestQueryForwardAndReverseTopPathsReturnMultipleRoutes(t *testing.T) {
	graph := newQueryGraph()
	for _, id := range []string{"source", "branchA", "branchB", "sink"} {
		addQueryNode(graph, &basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: id})
	}
	addQueryEdge(graph, "source", "branchA", basetypes.EdgeCalls)
	addQueryEdge(graph, "branchA", "sink", basetypes.EdgeCalls)
	addQueryEdge(graph, "source", "branchB", basetypes.EdgeCalls)
	addQueryEdge(graph, "branchB", "sink", basetypes.EdgeCalls)
	policy := Policy{AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, ReturnMode: ReturnTopPaths, MaxPaths: 10}

	engine := NewContextQueryEngine(graph)
	forward := mustQueryContext(t, engine, context.Background(), QueryRequest{
		Starts: []string{"source"}, Direction: DirectionForward, Policy: policy,
	})
	reverse := mustQueryContext(t, engine, context.Background(), QueryRequest{
		Starts: []string{"sink"}, Direction: DirectionReverse, Policy: policy,
	})

	require.Len(t, forward.Paths, 2)
	require.Len(t, reverse.Paths, 2)
	require.Equal(t, []string{"source", "branchA", "sink"}, forward.Paths[0].Nodes)
	require.Equal(t, []string{"source", "branchA", "sink"}, reverse.Paths[0].Nodes)
}

func TestQueryForwardProjectsInterfaceDispatch(t *testing.T) {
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

	engine := NewContextQueryEngine(graph, mustDispatchProjector(t, graph))
	result := mustQueryContext(t, engine, context.Background(), QueryRequest{
		Starts: []string{"source"}, Targets: []string{"sink"}, Direction: DirectionForward,
		Policy: Policy{AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeDispatchesTo}, IncludeDispatch: true},
	})

	require.Len(t, result.Paths, 1)
	require.Equal(t, []string{"source", "ifaceRun", "implRun", "sink"}, result.Paths[0].Nodes)
	require.Equal(t, basetypes.EdgeDispatchesTo, result.Paths[0].Edges[1].Kind)
}

func TestQueryForwardProjectsInterfaceDispatchWithUnownedInterfaceMethod(t *testing.T) {
	graph := newQueryGraph()
	addQueryNode(graph, &basetypes.Node{ID: "iface", Kind: basetypes.KindInterface, Name: "Runner"})
	addQueryNode(graph, &basetypes.Node{ID: "impl", Kind: basetypes.KindType, Name: "ShellRunner"})
	addQueryNode(graph, &basetypes.Node{ID: "ifaceRun", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Runner"})
	addQueryNode(graph, &basetypes.Node{ID: "implRun", Kind: basetypes.KindMethod, Name: "Run", TypeName: "ShellRunner", ArgCount: intPtr(1)})
	addQueryEdge(graph, "impl", "iface", basetypes.EdgeImplements)
	addQueryEdge(graph, "implRun", "impl", basetypes.EdgeMemberOf)

	projector := mustDispatchProjector(t, graph)
	edges, err := projector.OutgoingContext(context.Background(), "ifaceRun", Policy{IncludeDispatch: true})
	require.NoError(t, err)
	require.Len(t, edges, 1)
	require.Equal(t, "implRun", edges[0].To)
}

func TestGraphViewPreservesDistinctRouteEvidence(t *testing.T) {
	graph := newQueryGraph()
	addQueryNode(graph, &basetypes.Node{ID: "route", Kind: basetypes.KindContract, Name: "GET /users", Meta: map[string]any{basetypes.MetaContractType: basetypes.ContractHTTP}})
	addQueryNode(graph, &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "Handler"})
	addQueryEdge(graph, "handler", "route", basetypes.EdgeProvides)
	addQueryEdge(graph, "route", "handler", basetypes.EdgeRouteDispatches)

	view := NewContextGraphView(graph, NewContextRouteProjector(graph))
	edges, err := view.OutgoingContext(context.Background(), "route", Policy{
		AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeRouteDispatches}, IncludeRoutes: true,
	})
	require.NoError(t, err)
	require.Len(t, edges, 2)
	require.Equal(t, basetypes.EdgeRouteDispatches, edges[0].Kind)
	require.NotEqual(t, edges[0].Via, edges[1].Via)
}

func TestGraphViewContextQueryPropagatesCancellation(t *testing.T) {
	graph := newQueryGraph()
	addQueryNode(graph, &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "Source"})
	view := NewContextGraphView(graph)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := view.OutgoingContext(ctx, "source", Policy{})
	require.ErrorIs(t, err, context.Canceled)
	_, err = view.IncomingContext(ctx, "source", Policy{})
	require.ErrorIs(t, err, context.Canceled)
}

func TestDispatchProjectorScopesSameNamedTypes(t *testing.T) {
	graph := newQueryGraph()
	addScopedDispatchFixture(graph, "pkgA", "ifaceA", "implA", "ifaceRunA", "implRunA")
	addScopedDispatchFixture(graph, "pkgB", "ifaceB", "implB", "ifaceRunB", "implRunB")

	projector := mustDispatchProjector(t, graph)
	edges, err := projector.OutgoingContext(context.Background(), "ifaceRunA", Policy{IncludeDispatch: true})
	require.NoError(t, err)
	require.Len(t, edges, 1)
	require.Equal(t, "implRunA", edges[0].To)
}

func addScopedDispatchFixture(graph *graph_memory.Graph, pkg, iface, impl, ifaceRun, implRun string) {
	addQueryNode(graph, &basetypes.Node{ID: iface, Kind: basetypes.KindInterface, Name: "Runner", PkgName: pkg, Language: "go"})
	addQueryNode(graph, &basetypes.Node{ID: impl, Kind: basetypes.KindType, Name: "ShellRunner", PkgName: pkg, Language: "go"})
	addQueryNode(graph, &basetypes.Node{ID: ifaceRun, Kind: basetypes.KindMethod, Name: "Run", TypeName: "Runner", PkgName: pkg, Language: "go"})
	addQueryNode(graph, &basetypes.Node{ID: implRun, Kind: basetypes.KindMethod, Name: "Run", TypeName: "ShellRunner", PkgName: pkg, Language: "go"})
	addQueryEdge(graph, impl, iface, basetypes.EdgeImplements)
	addQueryEdge(graph, implRun, impl, basetypes.EdgeMemberOf)
}

func newQueryGraph() *graph_memory.Graph {
	return graph_memory.New()
}

func addQueryNode(graph *graph_memory.Graph, node *basetypes.Node) {
	graph.AddNodeContext(context.Background(), node)
}

func addQueryEdge(graph *graph_memory.Graph, from, to string, kind basetypes.EdgeKind) {
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: from, To: to, Kind: kind})
}

func intPtr(value int) *int {
	return &value
}
