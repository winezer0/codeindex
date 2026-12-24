package queryserv

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestChainCallsiteOwnerRejectsEnclosingBody checks innermost closure ownership before projection.
func TestChainCallsiteOwnerRejectsEnclosingBody(t *testing.T) {
	outer, closure, callee := chainDefinition("outer", 1, 40), chainDefinition("closure", 10, 20), chainDefinition("callee", 50, 60)
	closure.Kind = basetypes.KindClosure
	closure.InitNodeID()
	service := chainService(t, outer, closure, callee)
	for _, caller := range []*basetypes.Node{outer, closure} {
		t.Run(caller.Name, func(t *testing.T) {
			path := toolscontract.GraphPath{NodeIDs: []string{caller.ID, callee.ID}, Edges: []toolscontract.EdgeInfo{
				{From: caller.ID, To: callee.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 15, SourceCol: 3, CallerCallable: caller.ID},
			}}
			facts, err := service.QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: path})
			require.NoError(t, err)
			flow, valid := chainfuncsflow.Project(facts.Chain)
			require.Equal(t, caller.ID == closure.ID, valid)
			if valid {
				require.Equal(t, []chainfuncsflow.Function{chainFunction(closure), chainFunction(callee)}, flow.Functions)
			}
			// Strict occurrence identity remains available even when body ownership is unproven.
			raw, err := toolscontract.ChainFromPath(path)
			require.NoError(t, err)
			require.Equal(t, chainfuncsflow.ExactKey(raw), chainfuncsflow.ExactKey(facts.Chain))
		})
	}
}

// TestChainExternalIntermediateKeepsLocalOwner checks API declaration positions never become local bodies.
func TestChainExternalIntermediateKeepsLocalOwner(t *testing.T) {
	body := chainDefinition("execute", 1, 30)
	api := chainDefinition("Command", 0, 0)
	api.FilePath, api.StartCol, api.EndCol = "", 0, 0
	api.InitNodeID()
	value := chainDefinition("result", 21, 21)
	value.Kind = basetypes.KindVariable
	value.InitNodeID()
	path := toolscontract.GraphPath{NodeIDs: []string{body.ID, api.ID, value.ID}, Edges: []toolscontract.EdgeInfo{
		{From: body.ID, To: api.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 20, SourceCol: 3},
		{From: api.ID, To: value.ID, Kind: basetypes.EdgeReturnsTo, SourceFile: "main.go", Line: 20, SourceCol: 3, CallerCallable: body.ID},
	}}
	facts, err := chainService(t, body, api, value).QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: path})
	require.NoError(t, err)
	flow, valid := chainfuncsflow.Project(facts.Chain)
	require.True(t, valid)
	require.Equal(t, []chainfuncsflow.Function{chainFunction(body)}, flow.Functions)
	require.Equal(t, chainFunction(body), facts.Chain.Nodes[1].Owner)
	require.Equal(t, chainfuncsflow.Position{File: "main.go", Line: 20, Column: 3}, facts.Chain.Nodes[1].Position)
	conflict := chainDefinition("other", 40, 50)
	path.Edges[1].Line, path.Edges[1].CallerCallable = 45, conflict.ID
	facts, err = chainService(t, body, conflict, api, value).QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: path})
	require.NoError(t, err)
	_, valid = chainfuncsflow.Project(facts.Chain)
	require.False(t, valid)
}

// TestDispatchRecursionRetainsEveryEntry keeps a selected self-method as a real recursive occurrence.
func TestDispatchRecursionRetainsEveryEntry(t *testing.T) {
	nodes, path := dispatchFixture()
	body := nodes[2]
	path.NodeIDs[0], path.Edges[0].From = body.ID, body.ID
	path.Edges[0].Line = 15
	facts, err := chainService(t, nodes...).QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: path})
	require.NoError(t, err)
	flow, valid := chainfuncsflow.Project(facts.Chain)
	require.True(t, valid)
	require.Equal(t, []chainfuncsflow.Function{chainFunction(body), chainFunction(body)}, flow.Functions)
	require.Equal(t, []chainfuncsflow.Transition{chainfuncsflow.TransitionCall}, flow.Transitions)
	synchronous := flow.Key(true)
	path.Edges[0].Kind = basetypes.EdgeSpawns
	path.Edges[0].Meta = map[string]any{basetypes.MetaMode: basetypes.MetaModeGoroutine}
	facts, err = chainService(t, nodes...).QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: path})
	require.NoError(t, err)
	flow, valid = chainfuncsflow.Project(facts.Chain)
	require.True(t, valid)
	require.Equal(t, []chainfuncsflow.Function{chainFunction(body), chainFunction(body)}, flow.Functions)
	require.Equal(t, []chainfuncsflow.Transition{chainfuncsflow.TransitionSpawn}, flow.Transitions)
	require.NotEqual(t, synchronous, flow.Key(true))
}

// TestChainSourceOriginSurvivesPositionlessRoute keeps source identity independent of its consumer.
func TestChainSourceOriginSurvivesPositionlessRoute(t *testing.T) {
	route, handler := chainDefinition("route", 2, 2), chainDefinition("handler", 10, 30)
	route.Kind = basetypes.KindEvent
	route.InitNodeID()
	edge := toolscontract.EdgeInfo{From: route.ID, To: handler.ID, Kind: basetypes.EdgeRouteToHandler}
	edge.SetFrameworkBinding(basetypes.NewAuthoritativeRouteBinding("main.go", 2, "GET /exec", route.ID, handler.ID))
	facts, err := chainService(t, route, handler).QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{
		Path: toolscontract.GraphPath{NodeIDs: []string{route.ID, handler.ID}, Edges: []toolscontract.EdgeInfo{edge}},
	})
	require.NoError(t, err)
	require.Equal(t, chainfuncsflow.Position{File: "main.go", Line: 2, Column: 1}, facts.Chain.Nodes[0].Position)
	require.Empty(t, facts.Chain.Nodes[1].Position.File, "the missing callsite must not become the handler definition")
	flow, valid := chainfuncsflow.Project(facts.Chain)
	require.True(t, valid)
	require.Equal(t, []chainfuncsflow.Function{chainFunction(handler)}, flow.Functions)
}
