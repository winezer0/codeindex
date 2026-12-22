package traverse

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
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
	engine := mustEngine(t, graph)
	result := mustQueryContext(t, engine, context.Background(), QueryRequest{
		Starts: []string{"route"}, Direction: querypolicy.DirectionForward,
		Policy: Policy{
			AllowedKinds:         []basetypes.EdgeKind{basetypes.EdgeRouteToHandler, basetypes.EdgeCalls},
			IncludeRouteHandlers: true,
		},
	})
	require.Len(t, result.Paths, 1)
	require.Equal(t, []string{"route", "handler", "sink"}, result.Paths[0].Nodes)
	require.Equal(t, basetypes.EdgeRouteToHandler, result.Paths[0].Edges[0].Kind)
}
func TestQueryReverseUsesSinkAsInput(t *testing.T) {
	graph := newQueryGraph()
	addQueryNode(graph, &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "Handler"})
	addQueryNode(graph, &basetypes.Node{ID: "sink", Kind: basetypes.KindFunction, Name: "Sink"})
	addQueryNode(graph, &basetypes.Node{ID: "route", Kind: basetypes.KindContract, Name: "GET /unsafe", Meta: map[string]any{basetypes.MetaContractType: basetypes.ContractHTTP}})
	addQueryEdge(graph, "handler", "route", basetypes.EdgeProvides)
	addQueryEdge(graph, "handler", "sink", basetypes.EdgeCalls)
	engine := mustEngine(t, graph)
	result := mustQueryContext(t, engine, context.Background(), QueryRequest{
		Starts: []string{"sink"}, Direction: querypolicy.DirectionReverse,
		Policy: Policy{
			AllowedKinds:         []basetypes.EdgeKind{basetypes.EdgeRouteToHandler, basetypes.EdgeCalls},
			IncludeRouteHandlers: true,
		},
	})
	require.NotEmpty(t, result.Paths)
	require.Equal(t, []string{"route", "handler", "sink"}, result.Paths[0].Nodes)
}

func TestQueryReverseOmitsUncalledInterfaceDispatchRoots(t *testing.T) {
	graph := newQueryGraph()
	addQueryNode(graph, &basetypes.Node{ID: "runner-interface", Kind: basetypes.KindInterface, Name: "Runner"})
	addQueryNode(graph, &basetypes.Node{ID: "runner-type", Kind: basetypes.KindType, Name: "ConcreteRunner"})
	addQueryNode(graph, &basetypes.Node{ID: "interface-run", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Runner"})
	addQueryNode(graph, &basetypes.Node{ID: "concrete-run", Kind: basetypes.KindMethod, Name: "Run", TypeName: "ConcreteRunner"})
	addQueryNode(graph, &basetypes.Node{ID: "sink", Kind: basetypes.KindFunction, Name: "Sink"})
	addQueryEdge(graph, "runner-type", "runner-interface", basetypes.EdgeImplements)
	addQueryEdge(graph, "interface-run", "runner-interface", basetypes.EdgeMemberOf)
	addQueryEdge(graph, "concrete-run", "runner-type", basetypes.EdgeMemberOf)
	addQueryEdge(graph, "concrete-run", "sink", basetypes.EdgeCalls)

	result := mustQueryContext(t, mustEngine(t, graph), context.Background(), QueryRequest{
		Starts: []string{"sink"}, Direction: querypolicy.DirectionReverse,
		Policy: Policy{Profile: basetypes.FlowCall, AllowedFamilies: []basetypes.RelationFamily{basetypes.RelationExecution}, IncludeMethodDispatch: true},
	})
	require.Len(t, result.Paths, 1)
	require.Equal(t, []string{"concrete-run", "sink"}, result.Paths[0].Nodes)
}

func TestQueryInterfaceDispatchDefersToExactReceiverCallAtSameSourceSite(t *testing.T) {
	for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
		for _, sameColumn := range []bool{true, false} {
			name := "different source column"
			if sameColumn {
				name = "same source column"
			}
			t.Run(string(direction)+"/"+name, func(t *testing.T) {
				graph := newQueryGraph()
				for _, node := range []*basetypes.Node{
					{ID: "caller", Kind: basetypes.KindFunction, Name: "Caller"},
					{ID: "runner-interface", Kind: basetypes.KindInterface, Name: "Runner"},
					{ID: "runner-type", Kind: basetypes.KindType, Name: "ConcreteRunner"},
					{ID: "interface-run", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Runner"},
					{ID: "concrete-run", Kind: basetypes.KindMethod, Name: "Run", TypeName: "ConcreteRunner"},
					{ID: "sink", Kind: basetypes.KindFunction, Name: "Sink"},
				} {
					addQueryNode(graph, node)
				}
				addQueryEdge(graph, "runner-type", "runner-interface", basetypes.EdgeImplements)
				addQueryEdge(graph, "interface-run", "runner-interface", basetypes.EdgeMemberOf)
				addQueryEdge(graph, "concrete-run", "runner-type", basetypes.EdgeMemberOf)
				addQueryEdge(graph, "concrete-run", "sink", basetypes.EdgeCalls)
				abstractColumn, concreteColumn := 9, 9
				if !sameColumn {
					concreteColumn = 10
				}
				require.NoError(t, graph.AddEdgeContext(context.Background(), &basetypes.Edge{
					From: "caller", To: "interface-run", Kind: basetypes.EdgeCalls,
					SourceFile: "main.go", Line: 12, SourceCol: abstractColumn,
					Origin: basetypes.OriginLSPResolved, ResolutionState: basetypes.ResolutionResolved,
				}))
				require.NoError(t, graph.AddEdgeContext(context.Background(), &basetypes.Edge{
					From: "caller", To: "concrete-run", Kind: basetypes.EdgeCalls,
					SourceFile: "main.go", Line: 12, SourceCol: concreteColumn,
					Origin: basetypes.OriginASTResolved, ResolutionState: basetypes.ResolutionResolved,
					Meta: map[string]any{
						basetypes.MetaCallSiteID:         "typed-call-site",
						basetypes.MetaResolverReason:     basetypes.ResolverReasonTypedReceiver,
						basetypes.MetaCallReceiverValues: []string{"runner-local"},
						basetypes.MetaReceiverEvidence:   basetypes.ReceiverEvidenceTyped,
						basetypes.MetaReceiverType:       "ConcreteRunner",
					},
				}))

				projector := mustMethodDispatchProjector(t, graph)
				starts := []string{"caller"}
				targets := []string{"sink"}
				if direction == querypolicy.DirectionReverse {
					starts, targets = targets, nil
				}
				result := mustQueryContext(t, newEngine(graph, projector), context.Background(), QueryRequest{
					Starts: starts, Targets: targets, Direction: direction,
					Policy: Policy{
						Profile:               basetypes.FlowCall,
						AllowedKinds:          []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeMethodDispatchTo},
						IncludeMethodDispatch: true,
						ReturnMode:            querypolicy.ReturnTopPaths,
					},
				})
				if sameColumn {
					require.Len(t, result.Paths, 1)
					require.Equal(t, []string{"caller", "concrete-run", "sink"}, result.Paths[0].Nodes)
					return
				}
				require.Len(t, result.Paths, 2)
				require.Contains(t, [][]string{
					result.Paths[0].Nodes,
					result.Paths[1].Nodes,
				}, []string{"caller", "interface-run", "concrete-run", "sink"})
			})
		}
	}
}

func TestQueryBidirectionalFindsCallPath(t *testing.T) {
	graph := newQueryGraph()
	for _, id := range []string{"source", "middle", "sink"} {
		addQueryNode(graph, &basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: id})
	}
	addQueryEdge(graph, "source", "middle", basetypes.EdgeCalls)
	addQueryEdge(graph, "middle", "sink", basetypes.EdgeCalls)
	engine := newEngine(graph)
	result := mustQueryContext(t, engine, context.Background(), QueryRequest{
		Starts: []string{"source"}, Targets: []string{"sink"}, Direction: querypolicy.DirectionBidirectional,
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
	engine := newEngine(graph)
	result := mustQueryContext(t, engine, context.Background(), QueryRequest{
		Starts: []string{"source"}, Targets: []string{"sink"}, Direction: querypolicy.DirectionBidirectional,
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
	engine := newEngine(graph)
	result := mustQueryContext(t, engine, context.Background(), QueryRequest{
		Starts: []string{"sourceA", "sourceB"}, Targets: []string{"sinkA", "sinkB"}, Direction: querypolicy.DirectionBidirectional,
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
	engine := newEngine(graph)
	result := mustQueryContext(t, engine, context.Background(), QueryRequest{
		Starts: []string{"source"}, Targets: []string{"sink"}, Direction: querypolicy.DirectionBidirectional,
		Policy: Policy{Budget: Budget{MaxPaths: 10}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls},
			ReturnMode: querypolicy.ReturnTopPaths,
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
	engine := newEngine(graph)
	for _, mode := range []ReturnMode{querypolicy.ReturnBestPairs, querypolicy.ReturnShortestPair, querypolicy.ReturnTopPaths} {
		result := mustQueryContext(t, engine, context.Background(), QueryRequest{
			Starts: []string{"source"}, Targets: []string{"sink"}, Direction: querypolicy.DirectionBidirectional,
			Policy: Policy{Budget: Budget{MaxPaths: 10}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls},
				ReturnMode: mode,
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
	policy := Policy{Budget: Budget{MaxPaths: 10}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, ReturnMode: querypolicy.ReturnTopPaths}
	engine := newEngine(graph)
	forward := mustQueryContext(t, engine, context.Background(), QueryRequest{
		Starts: []string{"source"}, Direction: querypolicy.DirectionForward, Policy: policy,
	})
	reverse := mustQueryContext(t, engine, context.Background(), QueryRequest{
		Starts: []string{"sink"}, Direction: querypolicy.DirectionReverse, Policy: policy,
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
	engine := newEngine(graph, mustMethodDispatchProjector(t, graph))
	result := mustQueryContext(t, engine, context.Background(), QueryRequest{
		Starts: []string{"source"}, Targets: []string{"sink"}, Direction: querypolicy.DirectionForward,
		Policy: Policy{AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeMethodDispatchTo}, IncludeMethodDispatch: true},
	})
	require.Len(t, result.Paths, 1)
	require.Equal(t, []string{"source", "ifaceRun", "implRun", "sink"}, result.Paths[0].Nodes)
	require.Equal(t, basetypes.EdgeMethodDispatchTo, result.Paths[0].Edges[1].Kind)
}
func TestQueryForwardProjectsInterfaceDispatchWithUnownedInterfaceMethod(t *testing.T) {
	graph := newQueryGraph()
	addQueryNode(graph, &basetypes.Node{ID: "iface", Kind: basetypes.KindInterface, Name: "Runner"})
	addQueryNode(graph, &basetypes.Node{ID: "impl", Kind: basetypes.KindType, Name: "ShellRunner"})
	addQueryNode(graph, &basetypes.Node{ID: "ifaceRun", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Runner"})
	addQueryNode(graph, &basetypes.Node{ID: "implRun", Kind: basetypes.KindMethod, Name: "Run", TypeName: "ShellRunner", ArgCount: basetypes.ArityPtr(basetypes.ExactArity(1))})
	addQueryEdge(graph, "impl", "iface", basetypes.EdgeImplements)
	addQueryEdge(graph, "implRun", "impl", basetypes.EdgeMemberOf)
	projector := mustMethodDispatchProjector(t, graph)
	edges, err := projector.OutgoingContext(context.Background(), "ifaceRun", Policy{IncludeMethodDispatch: true})
	require.NoError(t, err)
	require.Len(t, edges, 1)
	require.Equal(t, "implRun", edges[0].To)
}
func TestGraphViewPreservesDistinctRouteEvidence(t *testing.T) {
	graph := newQueryGraph()
	addQueryNode(graph, &basetypes.Node{ID: "route", Kind: basetypes.KindContract, Name: "GET /users", Meta: map[string]any{basetypes.MetaContractType: basetypes.ContractHTTP}})
	addQueryNode(graph, &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "Handler"})
	addQueryEdge(graph, "handler", "route", basetypes.EdgeProvides)
	view := newContextGraphView(graph, newContextRouteHandlerProjector(graph))
	edges, err := view.OutgoingContext(context.Background(), "route", Policy{
		AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeRouteToHandler}, IncludeRouteHandlers: true,
	})
	require.NoError(t, err)
	require.Len(t, edges, 1)
	require.Equal(t, basetypes.EdgeRouteToHandler, edges[0].Kind)
}
func TestGraphViewExpandsPotentialCandidatesInBothDirections(t *testing.T) {
	graph := newQueryGraph()
	addQueryNode(graph, &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "Caller"})
	candidateA := (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "RunA", IsResolved: true}).ToNodeID()
	candidateB := (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "RunB", IsResolved: true}).ToNodeID()
	addQueryNode(graph, &basetypes.Node{ID: candidateA, Kind: basetypes.KindMethod, Name: "RunA"})
	addQueryNode(graph, &basetypes.Node{ID: candidateB, Kind: basetypes.KindMethod, Name: "RunB"})
	unresolved := (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", Method: "Run", IsResolved: false}).ToNodeID()
	addQueryEdgeWithMeta(graph, "caller", unresolved, basetypes.EdgeCalls, map[string]any{
		basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{
			{CandidateID: candidateA, Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: "test"}}},
			{CandidateID: candidateB, Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: "test"}}},
		},
	})
	view := newContextGraphView(graph)
	policy := Policy{AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, IncludePotentialCandidates: true, Confidence: ConfidenceFilter{States: []ResolutionState{querypolicy.StatePotential}}}
	outgoing, err := view.OutgoingContext(context.Background(), "caller", policy)
	require.NoError(t, err)
	require.Len(t, outgoing, 2)
	incoming, err := view.IncomingContext(context.Background(), candidateA, policy)
	require.NoError(t, err)
	require.Len(t, incoming, 1)
	require.Equal(t, candidateA, incoming[0].To)
	require.True(t, incoming[0].Meta[basetypes.MetaQueryCandidateBranch].(bool))
}
func TestGraphViewContextQueryPropagatesCancellation(t *testing.T) {
	graph := newQueryGraph()
	addQueryNode(graph, &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "Source"})
	view := newContextGraphView(graph)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := view.OutgoingContext(ctx, "source", Policy{})
	require.ErrorIs(t, err, context.Canceled)
	_, err = view.IncomingContext(ctx, "source", Policy{})
	require.ErrorIs(t, err, context.Canceled)
}
func TestMethodDispatchProjectorScopesSameNamedTypes(t *testing.T) {
	graph := newQueryGraph()
	addScopedDispatchFixture(graph, "pkgA", "ifaceA", "implA", "ifaceRunA", "implRunA")
	addScopedDispatchFixture(graph, "pkgB", "ifaceB", "implB", "ifaceRunB", "implRunB")
	projector := mustMethodDispatchProjector(t, graph)
	edges, err := projector.OutgoingContext(context.Background(), "ifaceRunA", Policy{IncludeMethodDispatch: true})
	require.NoError(t, err)
	require.Len(t, edges, 1)
	require.Equal(t, "implRunA", edges[0].To)
}

func TestCompatibleMethodScopeDoesNotTreatEmptyScopeAsWildcard(t *testing.T) {
	scoped := &basetypes.Node{
		Language: "go", WorkspaceID: "workspace", RepoPrefix: "repo",
		ProjectID: ".", ScopeID: "scope-a",
	}
	unscoped := &basetypes.Node{Language: "go"}
	require.False(t, compatibleMethodScope(scoped, unscoped))
	unscoped.Language = ""
	matching := *scoped
	matching.Language = ""
	require.True(t, compatibleMethodScope(scoped, &matching))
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
func addQueryEdgeWithMeta(graph *graph_memory.Graph, from, to string, kind basetypes.EdgeKind, meta map[string]any) {
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: from, To: to, Kind: kind, Meta: meta, Origin: basetypes.OriginASTInferredFallback})
}
func intPtr(value int) *int {
	return &value
}
