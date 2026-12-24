package queryserv

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestLiteralInvocationOwnership validates occurrence ranges without trusting an enclosing caller blindly.
func TestLiteralInvocationOwnership(t *testing.T) {
	outer, literal, callee := chainDefinition("outer", 1, 40), chainDefinition("literal", 10, 20), chainDefinition("callee", 50, 60)
	literal.Kind, literal.StartCol, literal.EndCol = basetypes.KindClosure, 3, 10
	literal.InitNodeID()
	span := basetypes.SyntaxFact{Type: "call_expression", StartByte: 20, EndByte: 200, StartLine: 10, StartCol: 3, EndLine: 20, EndCol: 12}
	tests := []struct {
		name      string
		change    func(*toolscontract.EdgeInfo)
		ambiguous bool
		valid     bool
	}{
		{name: "complete expression", valid: true},
		{name: "point literal invocation", valid: true, change: func(edge *toolscontract.EdgeInfo) { edge.Meta = nil }},
		{name: "spawn at literal anchor", valid: true, change: func(edge *toolscontract.EdgeInfo) {
			edge.Kind = basetypes.EdgeSpawns
			edge.Meta = map[string]any{basetypes.MetaMode: basetypes.MetaModeGoroutine}
		}},
		{name: "malformed supplied range", change: func(edge *toolscontract.EdgeInfo) {
			edge.Meta[basetypes.MetaCallSourceSpan] = nil
		}},
		{name: "range start conflicts with occurrence", change: func(edge *toolscontract.EdgeInfo) {
			other := span
			other.StartCol++
			edge.Meta[basetypes.MetaCallSourceSpan] = other
		}},
		{name: "range exceeds caller", change: func(edge *toolscontract.EdgeInfo) {
			other := span
			other.EndLine = 45
			edge.Meta[basetypes.MetaCallSourceSpan] = other
		}},
		{name: "range belongs to literal body", change: func(edge *toolscontract.EdgeInfo) {
			other := span
			other.EndLine, other.EndCol = 15, 5
			edge.Meta[basetypes.MetaCallSourceSpan] = other
		}},
		{name: "caller conflicts with enclosing body", change: func(edge *toolscontract.EdgeInfo) {
			edge.CallerCallable = literal.ID
		}},
		{name: "missing caller", change: func(edge *toolscontract.EdgeInfo) {
			edge.CallerCallable = "missing"
		}},
		{name: "missing column", change: func(edge *toolscontract.EdgeInfo) { edge.SourceCol = 0 }},
		{name: "inner call cannot borrow outer owner", change: func(edge *toolscontract.EdgeInfo) {
			edge.Meta, edge.Line = nil, 15
		}},
		{name: "other callee cannot exclude literal", change: func(edge *toolscontract.EdgeInfo) {
			edge.Meta, edge.To = nil, callee.ID
		}},
		{name: "ambiguous literal at same anchor", ambiguous: true, change: func(edge *toolscontract.EdgeInfo) { edge.Meta = nil }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			edge := toolscontract.EdgeInfo{From: outer.ID, To: literal.ID, Kind: basetypes.EdgeCalls,
				SourceFile: "main.go", Line: 10, SourceCol: 3, CallerCallable: outer.ID,
				Meta: map[string]any{basetypes.MetaCallSourceSpan: span}}
			if test.change != nil {
				test.change(&edge)
			}
			nodes := []*basetypes.Node{outer, literal, callee}
			if test.ambiguous {
				other := *literal
				other.Name, other.QualName = "ambiguous", "pkg.ambiguous"
				other.InitNodeID()
				nodes = append(nodes, &other)
			}
			path := toolscontract.GraphPath{NodeIDs: []string{edge.From, edge.To}, Edges: []toolscontract.EdgeInfo{edge}}
			before, err := json.Marshal(path)
			require.NoError(t, err)
			facts, err := chainService(t, nodes...).QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: path})
			require.NoError(t, err)
			flow, valid := chainfuncsflow.Project(facts.Chain)
			require.Equal(t, test.valid, valid)
			if valid {
				require.Equal(t, []chainfuncsflow.Function{chainFunction(outer), chainFunction(literal)}, flow.Functions)
				transition := chainfuncsflow.TransitionCall
				if edge.Kind == basetypes.EdgeSpawns {
					transition = chainfuncsflow.TransitionSpawn
				}
				require.Equal(t, []chainfuncsflow.Transition{transition}, flow.Transitions)
			}
			raw, err := toolscontract.ChainFromPath(path)
			require.NoError(t, err)
			if edge.HasChainPosition() {
				require.NotEmpty(t, chainfuncsflow.ExactKey(raw))
			} else {
				require.Empty(t, chainfuncsflow.ExactKey(raw))
			}
			require.Equal(t, chainfuncsflow.ExactKey(raw), chainfuncsflow.ExactKey(facts.Chain))
			after, err := json.Marshal(path)
			require.NoError(t, err)
			require.Equal(t, string(before), string(after))
		})
	}
}

// TestPointLiteralInvocationRejectsIncompleteExtent requires the whole literal to belong to the proven caller.
func TestPointLiteralInvocationRejectsIncompleteExtent(t *testing.T) {
	for _, test := range []struct {
		name            string
		endLine, endCol int
	}{
		{name: "unknown end column", endLine: 20},
		{name: "literal exceeds enclosing callable", endLine: 50, endCol: 10},
	} {
		t.Run(test.name, func(t *testing.T) {
			outer, literal := chainDefinition("outer", 1, 40), chainDefinition("literal", 10, test.endLine)
			literal.Kind, literal.StartCol, literal.EndCol = basetypes.KindClosure, 3, test.endCol
			literal.InitNodeID()
			path := toolscontract.GraphPath{NodeIDs: []string{outer.ID, literal.ID}, Edges: []toolscontract.EdgeInfo{
				{From: outer.ID, To: literal.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 10, SourceCol: 3, CallerCallable: outer.ID},
			}}
			facts, err := chainService(t, outer, literal).QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: path})
			require.NoError(t, err)
			_, valid := chainfuncsflow.Project(facts.Chain)
			require.False(t, valid)
			raw, err := toolscontract.ChainFromPath(path)
			require.NoError(t, err)
			require.Equal(t, chainfuncsflow.ExactKey(raw), chainfuncsflow.ExactKey(facts.Chain))
		})
	}
}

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
